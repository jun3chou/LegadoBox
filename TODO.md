# TODO

- [ ] **Box 更新后安卓端下拉刷新自动重载新版页面**（记录于 2026-12-13）
  - **问题现象**：Box 更新后若改动了前端按钮或样式，安卓端下拉刷新不会更新页面，需要杀后台重进（或切回设备列表再重新进入设备）才生效；网页端直接刷新即可生效。
  - **原因定位**：
    - `kindle-server/handlers.go` 已对 `/` 设置 `Cache-Control: no-store` 且对静态资源拼了内容哈希（`?v=<hash>`）。
    - 安卓端进入设备页后隐藏了原生刷新按钮（`android-app/app/src/main/java/cn/legadobox/companion/MainActivity.java`），页面内下拉刷新由 `kindle-server/web/app.js` 的 `initPullToRefresh` / `runRefreshAction` 接管，仅刷新接口数据，不调用 `location.reload()`。
  - **推荐方案**：
    - **方案一（推荐，仅改 `kindle-server`）**：在 `handlers.go` 的 `initWebAssets()` 计算整体前端指纹 `uiHash`，注入 `index.html` 并在 `/api/status` 返回；`app.js` 在下拉刷新检测到 `uiHash` 或 `version` 变化时自动执行 `location.reload()`。
    - **方案二（可选兜底，改 `android-app`）**：在 App 内更新 Box 重启完成后顺手调用 `webView.clearCache(true)`。
  - **待确认策略**：实施前确认是「仅下拉刷新时检测到新版再整页重载」，还是「下拉刷新 + 切回前台/轮询（无弹窗且非忙碌时）自动重载」。
