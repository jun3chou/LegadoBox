import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
const { chromium } = createRequire(import.meta.url)('playwright');

function createMockServer(page, opts = {}) {
  const state = {
    mode: opts.mode || 'manual',
    autoStartEnabled: !!opts.autoStartEnabled,
    bmState: opts.bmState || 'missing',
    configPath: '',
    backupExists: false,
    daemonRunning: true,
    legadoRunning: false,
    testCalls: 0,
    actions: [],
  };

  const mappingsReady = [
    {
      section: 'device.remote.buttons',
      key: '109',
      direction: 'next',
      current: '/mnt/us/kindle-button-mapper/scripts/auto.sh next_page',
      target: 'sh /mnt/us/legado-box/bm.sh next',
      bridged: false,
    },
    {
      section: 'device.remote.buttons',
      key: '104',
      direction: 'prev',
      current: 'sh /mnt/us/kindle-button-mapper/scripts/auto.sh prev_page <img src=x onerror=window.__xss=1>',
      target: 'sh /mnt/us/legado-box/bm.sh prev',
      bridged: false,
    },
  ];
  const mappingsActive = mappingsReady.map(m => ({ ...m, current: m.target, bridged: true }));

  const bmPayload = () => ({
    ok: true,
    state: state.bmState,
    daemonRunning: state.daemonRunning,
    configPath: state.configPath,
    backupExists: state.backupExists,
    bmScriptPath: '/mnt/us/legado-box/bm.sh',
    nextCmd: 'sh /mnt/us/legado-box/bm.sh next',
    prevCmd: 'sh /mnt/us/legado-box/bm.sh prev',
    mappings: state.bmState === 'active' ? mappingsActive : state.bmState === 'ready' ? mappingsReady : [],
    legadoRunning: state.legadoRunning,
  });

  const setup = () => page.route('**/*', async route => {
    const req = route.request();
    const url = new URL(req.url());
    if (url.origin !== 'http://box.test') return route.abort();
    const name = url.pathname;
    if (name === '/' || /^\/assets\/[\w.-]+$/.test(name)) {
      const file = name === '/' ? 'index.html' : name.slice(8);
      return route.fulfill({ path: fileURLToPath(new URL('../../kindle-server/web/' + file, import.meta.url)) });
    }
    const ok = data => route.fulfill({ json: { ok: true, ...data } });
    if (name === '/api/auth/status') return ok({ authenticated: true });
    if (name === '/api/status') return ok({ model: 'PW4', mode: state.mode, legadoVersion: '0.7.1', legadoRunning: state.legadoRunning });
    if (name === '/api/legado/autostart') {
      if (req.method() === 'POST') {
        const body = req.postDataJSON();
        state.autoStartEnabled = !!body.enabled;
        state.actions.push('autostart:' + state.autoStartEnabled);
      }
      return ok({ enabled: state.autoStartEnabled, installed: true, hookActive: state.autoStartEnabled });
    }
    if (name === '/api/device/button-mapper') {
      if (req.method() === 'GET') {
        const p = url.searchParams.get('path');
        if (p) {
          state.configPath = p;
          state.bmState = 'ready';
        }
        return route.fulfill({ json: bmPayload() });
      }
      const body = req.postDataJSON();
      state.actions.push(body.action);
      if (body.action === 'apply') {
        state.bmState = 'active';
        state.backupExists = true;
        return route.fulfill({ json: { ...bmPayload(), message: '已备份原配置、接入翻页桥接并热重载 Button Mapper' } });
      }
      if (body.action === 'restore') {
        state.bmState = 'ready';
        state.backupExists = false;
        return route.fulfill({ json: { ...bmPayload(), message: '已从备份还原原配置并热重载 Button Mapper' } });
      }
      if (body.action === 'test') {
        state.testCalls++;
        return ok({ message: '已发送一次「下一页」测试指令' });
      }
    }
    if (name === '/api/sync/config') return ok({ lanSyncEnabled: false, readingDevices: [] });
    if (name === '/api/webdav-config') return ok({ config: { configured: false } });
    return ok({ items: [], groups: [], peers: [] });
  });

  return { state, setup };
}

test('蓝牙翻页器入口、完整状态流转、XSS 转义与手动命令折叠', async t => {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 320, height: 640 }, isMobile: true, hasTouch: true });
  page.setDefaultTimeout(5000);
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  page.on('dialog', d => { errors.push(d.message()); d.dismiss(); });

  const mock = createMockServer(page, { mode: 'manual', autoStartEnabled: false, bmState: 'missing' });
  await mock.setup();
  await page.goto('http://box.test/');

  await page.locator('#navBar button').nth(3).tap();
  await page.locator('#mgmtTabSeg button').nth(2).tap();
  await page.locator('#btMapperSettingRow').waitFor();

  // Entry sits directly below fontsSettingRow in Reading Config group
  const orderOk = await page.evaluate(() => {
    const fonts = document.getElementById('fontsSettingRow');
    const bt = document.getElementById('btMapperSettingRow');
    return fonts && bt && fonts.parentElement === bt.parentElement && fonts.nextElementSibling === bt;
  });
  assert.equal(orderOk, true);

  // Open modal -> missing state + keepalive bar visible (manual + autoStart off)
  await page.locator('#btMapperSettingRow').tap();
  await page.locator('#btMapperModal.is-open').waitFor();
  assert.equal(await page.locator('#btMapperKeepAliveBar').isVisible(), true);
  assert.equal(await page.locator('#btMapperModalChip').textContent(), '未检测到');

  // Enable auto-start from keepalive bar -> bar disappears
  await page.locator('#btMapperKeepAliveBtn').tap();
  await page.waitForFunction(() => document.getElementById('btMapperKeepAliveBar').hidden === true);
  assert.equal(mock.state.autoStartEnabled, true);

  // Custom path probe -> ready state with XSS escaped
  await page.locator('#btMapperPathInput').fill('/mnt/us/extensions/bm/config.ini');
  await page.locator('#btMapperProbeBtn').tap();
  await page.locator('#btMapperApplyBtn').waitFor();
  assert.equal(await page.evaluate(() => !!window.__xss), false);
  assert.equal(await page.locator('#btMapperModalChip').textContent(), '可一键接入');

  // No horizontal overflow at 320px in light mode
  assert.equal(await page.locator('#btMapperModal .modal-card').evaluate(e => e.scrollWidth <= e.clientWidth), true);

  // Apply bridge -> active state + row badge updates
  await page.locator('#btMapperApplyBtn').tap();
  await page.locator('#btMapperTestBtn').waitFor();
  assert.equal(await page.locator('#btMapperModalChip').textContent(), '已接入');
  assert.equal(await page.locator('#btMapperRowBadge').textContent(), '已接入');

  // Test next page
  await page.locator('#btMapperTestBtn').tap();
  await page.waitForFunction(() => true);
  assert.equal(mock.state.testCalls, 1);

  // Expand manual commands and check both lines
  await page.locator('#btMapperManualDetails summary').tap();
  assert.equal(await page.locator('#btMapperNextCmd').textContent(), 'sh /mnt/us/legado-box/bm.sh next');
  assert.equal(await page.locator('#btMapperPrevCmd').textContent(), 'sh /mnt/us/legado-box/bm.sh prev');

  // Restore via confirm dialog -> back to ready
  await page.locator('#btMapperRestoreBtn').tap();
  await page.locator('#confirmModal.is-open').waitFor();
  await page.locator('#confirmOkBtn').tap();
  await page.locator('#btMapperApplyBtn').waitFor();
  assert.equal(await page.locator('#btMapperModalChip').textContent(), '可一键接入');

  // Check dark theme & wider viewports (360px, 1024px) have no overflow
  await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'));
  for (const vp of [{ width: 360, height: 740 }, { width: 1024, height: 768 }]) {
    await page.setViewportSize(vp);
    assert.equal(await page.locator('#btMapperModal .modal-card').evaluate(e => e.scrollWidth <= e.clientWidth), true);
  }

  assert.deepEqual(errors, []);
});

test('保活提示条仅在未开后台常驻且未开随阅读启停时显示', async t => {
  const browser = await chromium.launch();
  t.after(() => browser.close());

  for (const tc of [
    { name: 'daemon only', mode: 'daemon', autoStartEnabled: false, wantVisible: false },
    { name: 'autostart only', mode: 'manual', autoStartEnabled: true, wantVisible: false },
    { name: 'neither enabled', mode: 'manual', autoStartEnabled: false, wantVisible: true },
  ]) {
    await t.test(tc.name, async () => {
      const page = await browser.newPage({ viewport: { width: 360, height: 720 }, isMobile: true, hasTouch: true });
      const mock = createMockServer(page, { mode: tc.mode, autoStartEnabled: tc.autoStartEnabled, bmState: 'active' });
      await mock.setup();
      await page.goto('http://box.test/');
      await page.locator('#navBar button').nth(3).tap();
      await page.locator('#mgmtTabSeg button').nth(2).tap();
      await page.locator('#btMapperSettingRow').tap();
      await page.locator('#btMapperModal.is-open').waitFor();
      await page.locator('#btMapperTestBtn').waitFor();
      assert.equal(await page.locator('#btMapperKeepAliveBar').isVisible(), tc.wantVisible);
      await page.close();
    });
  }
});
