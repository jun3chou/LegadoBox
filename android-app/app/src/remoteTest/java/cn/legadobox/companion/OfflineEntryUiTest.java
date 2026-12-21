package cn.legadobox.companion;

import static org.junit.Assert.*;
import static org.robolectric.util.ReflectionHelpers.*;
import android.net.Uri;
import android.view.MotionEvent;
import android.view.View;
import android.widget.FrameLayout;
import cn.legadobox.companion.ui.KindleShowcaseViews.MenuIconView;
import cn.legadobox.companion.ui.PullToRefreshLayout;
import cn.legadobox.companion.install.AppSelfUpdateManager.AppUpdateCheckResult;
import android.view.ViewGroup;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebViewClient;
import android.webkit.WebView;
import android.webkit.ValueCallback;
import android.widget.TextView;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.reader.LocalLibraryStore;
import cn.legadobox.companion.reader.ReaderModels;
import cn.legadobox.companion.store.DeviceStore;
import cn.legadobox.companion.ui.OfflineBoxView;
import java.io.File;
import java.io.FileOutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import org.json.JSONObject;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.Shadows;
import org.robolectric.annotation.Config;

@RunWith(RobolectricTestRunner.class)
@Config(manifest = Config.NONE, sdk = 35, qualifiers = "zh-rCN-w360dp-h780dp-mdpi")
public class OfflineEntryUiTest {
    private View find(View view, String label) {
        if (view instanceof TextView t && label.contentEquals(t.getText())) return view;
        if (view instanceof ViewGroup group) {
            for (int i = 0; i < group.getChildCount(); i++) {
                View match = find(group.getChildAt(i), label);
                if (match != null) return match;
            }
        }
        return null;
    }

    @Test public void deviceBridgeDoesNotAdvertisePhoneActions() throws Exception {
        Class<?> bridge = Class.forName(MainActivity.class.getName() + "$CompanionBridge");
        for (var method : bridge.getDeclaredMethods()) {
            if (method.isAnnotationPresent(android.webkit.JavascriptInterface.class))
                assertFalse(List.of("openLocalReader", "cacheBookForOffline", "deleteCachedBook",
                        "deleteCachedFont", "getLocalReaderStateJson").contains(method.getName()));
        }
    }

    @Test public void devicePageOnlyReceivesDataAndChangedInsets() {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            setField(activity, "store", new DeviceStore(activity));
            callInstanceMethod(activity, "initThemeColors");
            callInstanceMethod(activity, "buildUi");
            List<String> messages = new ArrayList<>();
            WebView page = new WebView(activity) {
                @Override public void evaluateJavascript(String js, ValueCallback<String> result) {
                    messages.add(js);
                    if (result != null) result.onReceiveValue("true");
                }
            };
            setField(activity, "webView", page);
            setField(activity, "insetTopPx", 48);
            setField(activity, "insetBottomPx", 24);
            callInstanceMethod(activity, "configureWebView", ClassParameter.from(WebView.class, page));
            WebViewClient client = Shadows.shadowOf(page).getWebViewClient();
            client.onPageFinished(page, "https://box.invalid/#status");
            client.onPageFinished(page, "https://box.invalid/#status");
            callInstanceMethod(activity, "pushSafeAreaInsetToWeb");
            assertEquals(1, messages.size());
            assertTrue(messages.get(0).contains("onCompanionPageReady(48,24,"));
            setField(activity, "insetTopPx", 28);
            callInstanceMethod(activity, "pushSafeAreaInsetToWeb");
            callInstanceMethod(activity, "pushSafeAreaInsetToWeb");
            assertEquals(2, messages.size());
            assertTrue(messages.get(1).contains("onCompanionInsets(28,24)"));
            callInstanceMethod(activity, "pushWebConnectionState", ClassParameter.from(boolean.class, false));
            assertEquals(3, messages.size());
            assertTrue(messages.get(2).contains("onCompanionConnection(false)"));
            for (String message : messages) {
                assertFalse(message.contains("document."));
                assertFalse(message.contains("localStorage"));
                assertFalse(message.contains("innerHTML"));
            }
        }
    }

    @Test public void recognizedBoxHeaderSuppressesNativeBarWithoutAnotherBridgeCallback() {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            setField(activity, "store", new DeviceStore(activity));
            callInstanceMethod(activity, "initThemeColors");
            callInstanceMethod(activity, "buildUi");
            android.webkit.WebView web = getField(activity, "webView");
            View bar = getField(activity, "webNativeTopBar");
            setField(activity, "webPageReady", true);
            var target = ClassParameter.from(android.webkit.WebView.class, web);
            callInstanceMethod(activity, "onWebLayoutReady", target, ClassParameter.from(boolean.class, false));
            assertEquals(View.VISIBLE, bar.getVisibility());
            callInstanceMethod(activity, "onWebLayoutReady", target, ClassParameter.from(boolean.class, true));
            assertEquals(View.GONE, bar.getVisibility());
            setField(activity, "webBridgeAcked", true);
            callInstanceMethod(activity, "onWebLayoutReady", target, ClassParameter.from(boolean.class, false));
            assertEquals(View.GONE, bar.getVisibility());
        }
    }

    @Test public void cardOpensLocalPage() { checkOfflineEntry(false); }
    @Test public void gridOpensLocalPage() { checkOfflineEntry(true); }

    @Test
    public void offlineReadUriDoesNotCrashOnOpaqueOrHierarchicalUrl() {
        var ctx = RuntimeEnvironment.getApplication();
        BoundDevice dev = new BoundDevice();
        dev.deviceId = "offline-uri-test";
        dev.lastIp = "192.0.2.7";
        dev.port = 9527;
        List<String> opened = new ArrayList<>();
        OfflineBoxView view = new OfflineBoxView(ctx, dev, () -> {}, () -> {}, "{\"books\":{}}", opened::add);
        WebViewClient client = Shadows.shadowOf(view).getWebViewClient();
        assertNotNull(client);

        for (final String urlStr : new String[]{"box:read?id=local_abc%201", "box://read?id=local_xyz"}) {
            final Uri uri = Uri.parse(urlStr);
            WebResourceRequest req = new WebResourceRequest() {
                @Override public Uri getUrl() { return uri; }
                @Override public boolean isForMainFrame() { return true; }
                @Override public boolean isRedirect() { return false; }
                @Override public boolean hasGesture() { return true; }
                @Override public String getMethod() { return "GET"; }
                @Override public Map<String, String> getRequestHeaders() { return Collections.emptyMap(); }
            };
            assertTrue(client.shouldOverrideUrlLoading(view, req));
        }
        assertEquals(List.of("local_abc 1", "local_xyz"), opened);
    }

    @Test
    public void offlineReconnectUriTriggersCallback() {
        var ctx = RuntimeEnvironment.getApplication();
        BoundDevice dev = new BoundDevice();
        dev.deviceId = "offline-reconnect-test";
        dev.lastIp = "192.0.2.7";
        dev.port = 9527;
        int[] calls = {0};
        OfflineBoxView view = new OfflineBoxView(ctx, dev, () -> {}, () -> {}, "{\"books\":{}}", id -> {}, () -> calls[0]++);
        WebViewClient client = Shadows.shadowOf(view).getWebViewClient();
        assertNotNull(client);

        for (final String urlStr : new String[]{"box:reconnect", "box://reconnect"}) {
            final Uri uri = Uri.parse(urlStr);
            WebResourceRequest req = new WebResourceRequest() {
                @Override public Uri getUrl() { return uri; }
                @Override public boolean isForMainFrame() { return true; }
                @Override public boolean isRedirect() { return false; }
                @Override public boolean hasGesture() { return true; }
                @Override public String getMethod() { return "GET"; }
                @Override public Map<String, String> getRequestHeaders() { return Collections.emptyMap(); }
            };
            assertTrue(client.shouldOverrideUrlLoading(view, req));
        }
        assertEquals(2, calls[0]);
    }

    @Test
    public void offlineDeviceJsUsesNoStoreAndReflectsSavedLocalProgress() throws Exception {
        var ctx = RuntimeEnvironment.getApplication();
        File tmpRoot = new File(ctx.getCacheDir(), "offline_prog_test_" + System.nanoTime());
        LocalLibraryStore store = new LocalLibraryStore(tmpRoot);
        String devId = "offline-prog-dev";
        String bookId = "book_prog_1";
        File bookFile = store.getBookFile(devId, bookId, "txt");
        bookFile.getParentFile().mkdirs();
        try (FileOutputStream fos = new FileOutputStream(bookFile)) {
            fos.write("章节内容占位".getBytes(StandardCharsets.UTF_8));
        }
        ReaderModels.ReadingProgress initProg = new ReaderModels.ReadingProgress("0", 0, 0, "初始", false, 100);
        ReaderModels.CachedBookMeta meta = new ReaderModels.CachedBookMeta(
                bookId, "测试进度书", "作者", "txt", "original.txt", bookFile.length(), "etag1", false,
                Arrays.asList(
                        new ReaderModels.ChapterEntry(0, "第一章", "", 0, 10, 10),
                        new ReaderModels.ChapterEntry(1, "第二章", "", 10, 20, 10),
                        new ReaderModels.ChapterEntry(2, "第三章", "", 20, 30, 10),
                        new ReaderModels.ChapterEntry(3, "第四章", "", 30, 40, 10)
                ),
                initProg, initProg, initProg, false, false, 100, 100
        );
        store.saveBookMeta(devId, meta);
        store.saveLocalProgress(devId, bookId,
                new ReaderModels.ReadingProgress("3", 3, 420, "第四章离线进度上下文", false, 200));

        String libJson = store.buildOfflineLibraryJson(devId);
        JSONObject bookObj = new JSONObject(libJson).getJSONObject("books").getJSONObject(bookId);
        assertEquals(4, bookObj.getInt("chapterIndex"));
        assertEquals("第四章离线进度上下文", bookObj.getString("context"));
        assertTrue(bookObj.getBoolean("dirty"));

        BoundDevice dev = new BoundDevice();
        dev.deviceId = devId;
        dev.lastIp = "192.0.2.7";
        dev.port = 9527;
        java.util.concurrent.atomic.AtomicBoolean loaded = new java.util.concurrent.atomic.AtomicBoolean();
        OfflineBoxView view = new OfflineBoxView(ctx, dev, () -> {}, () -> {},
                () -> { loaded.set(true); return libJson; }, null, null, null, null);
        assertFalse(loaded.get());
        WebViewClient client = Shadows.shadowOf(view).getWebViewClient();
        assertNotNull(client);

        final Uri jsUri = Uri.parse(dev.baseUrl() + "/assets/offline-device.js");
        WebResourceRequest req = new WebResourceRequest() {
            @Override public Uri getUrl() { return jsUri; }
            @Override public boolean isForMainFrame() { return false; }
            @Override public boolean isRedirect() { return false; }
            @Override public boolean hasGesture() { return false; }
            @Override public String getMethod() { return "GET"; }
            @Override public Map<String, String> getRequestHeaders() { return Collections.emptyMap(); }
        };
        WebResourceResponse resp = client.shouldInterceptRequest(view, req);
        assertNotNull(resp);
        assertNotNull(resp.getResponseHeaders());
        assertEquals("no-store", resp.getResponseHeaders().get("Cache-Control"));
        String body = new String(resp.getData().readAllBytes(), StandardCharsets.UTF_8);
        assertTrue(body.contains("第四章离线进度上下文"));
    }

    @Test
    public void offlineCoverRouteAndCacheDeleteUrisWork() throws Exception {
        var ctx = RuntimeEnvironment.getApplication();
        File tmpRoot = new File(ctx.getCacheDir(), "offline_cov_test_" + System.nanoTime());
        LocalLibraryStore store = new LocalLibraryStore(tmpRoot);
        String devId = "offline-cov-dev";
        String bookId = "book_cov_1";
        byte[] fakePng = new byte[]{(byte) 0x89, 'P', 'N', 'G', 1, 2, 3, 4};
        File savedCover = store.saveCoverBytes(devId, bookId, fakePng, "png");
        assertNotNull(savedCover);

        BoundDevice dev = new BoundDevice();
        dev.deviceId = devId;
        dev.lastIp = "192.0.2.7";
        dev.port = 9527;
        List<String> delBooks = new ArrayList<>();
        List<String> delFonts = new ArrayList<>();
        OfflineBoxView view = new OfflineBoxView(
                ctx, dev, () -> {}, () -> {}, "{\"books\":{}}",
                id -> {}, () -> {},
                id -> store.ensureLocalCoverFile(devId, id),
                new OfflineBoxView.CacheActionHandler() {
                    @Override public void deleteBook(String id) { delBooks.add(id); }
                    @Override public void deleteFont(String name) { delFonts.add(name); }
                }
        );
        WebViewClient client = Shadows.shadowOf(view).getWebViewClient();
        assertNotNull(client);

        // Existing offline cover -> 200 image/png
        WebResourceRequest covReq = new WebResourceRequest() {
            @Override public Uri getUrl() { return Uri.parse(dev.baseUrl() + "/api/shelf/cover?file=offline%3A" + bookId); }
            @Override public boolean isForMainFrame() { return false; }
            @Override public boolean isRedirect() { return false; }
            @Override public boolean hasGesture() { return false; }
            @Override public String getMethod() { return "GET"; }
            @Override public Map<String, String> getRequestHeaders() { return Collections.emptyMap(); }
        };
        WebResourceResponse covResp = client.shouldInterceptRequest(view, covReq);
        assertNotNull(covResp);
        assertEquals(200, covResp.getStatusCode());
        assertEquals("image/png", covResp.getMimeType());
        assertEquals(fakePng.length, covResp.getData().readAllBytes().length);

        // Missing cover -> 404
        WebResourceRequest missReq = new WebResourceRequest() {
            @Override public Uri getUrl() { return Uri.parse(dev.baseUrl() + "/api/shelf/cover?file=offline%3Amissing_book"); }
            @Override public boolean isForMainFrame() { return false; }
            @Override public boolean isRedirect() { return false; }
            @Override public boolean hasGesture() { return false; }
            @Override public String getMethod() { return "GET"; }
            @Override public Map<String, String> getRequestHeaders() { return Collections.emptyMap(); }
        };
        WebResourceResponse missResp = client.shouldInterceptRequest(view, missReq);
        assertNotNull(missResp);
        assertEquals(404, missResp.getStatusCode());

        // Delete cache/font URIs route cleanly
        for (final String urlStr : new String[]{"box://delete-cache?id=book_cov_1", "box://delete-font?name=LXGW.ttf"}) {
            final Uri uri = Uri.parse(urlStr);
            WebResourceRequest req = new WebResourceRequest() {
                @Override public Uri getUrl() { return uri; }
                @Override public boolean isForMainFrame() { return true; }
                @Override public boolean isRedirect() { return false; }
                @Override public boolean hasGesture() { return true; }
                @Override public String getMethod() { return "GET"; }
                @Override public Map<String, String> getRequestHeaders() { return Collections.emptyMap(); }
            };
            assertTrue(client.shouldOverrideUrlLoading(view, req));
        }
        assertEquals(List.of("book_cov_1"), delBooks);
        assertEquals(List.of("LXGW.ttf"), delFonts);
    }

    @Test public void hubKeepsRemoteAndSlidersSeparateFromDeviceActions() throws Exception {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            DeviceStore store = new DeviceStore(activity);
            DiscoveredDevice dev = new DiscoveredDevice();
            dev.deviceId = "menu-test";
            dev.deviceAlias = "测试设备";
            dev.firmware = "5.20.2";
            store.upsertDiscovered(dev, false);
            setField(activity, "store", store);
            setField(activity, "rootContainer", new FrameLayout(activity));
            setField(activity, "cachedAppUpdate", AppUpdateCheckResult.fromJson(
                    new JSONObject().put("ok", true).put("hasUpdate", true)));
            callInstanceMethod(activity, "initThemeColors");
            callInstanceMethod(activity, "buildUi");
            ViewGroup hub = getField(activity, "hubView");
            ViewGroup header = (ViewGroup) hub.getChildAt(0);
            assertEquals(3, header.getChildCount());
            assertEquals("音量键翻页遥控", header.getChildAt(1).getContentDescription());
            View more = header.getChildAt(2);
            View icon = ((ViewGroup) more).getChildAt(0);
            assertTrue(icon instanceof MenuIconView);
            assertSame(MenuIconView.Kind.SLIDERS, getField(icon, "kind"));
            assertEquals("布局与更新，有可用更新", more.getContentDescription());
            assertEquals(View.VISIBLE, ((View)getField(activity,"hubUpdateDot")).getVisibility());
            assertNull(find(header, "设备离线"));
            assertNotNull(find(hub, "离线"));
            assertNull(find(hub, dev.firmware));
            assertNotNull(find(hub,"＋ 添加设备"));
            more.performClick();
            View menu = getField(activity, "popoverCard");
            assertNotNull(find(menu, "更新中心"));
            assertNotNull(find(menu, "切换为网格"));
            assertNull(find(menu, "移除设备"));
            callInstanceMethod(activity, "dismissPopoverMenu", ClassParameter.from(Runnable.class,null));
            Map<String,View> cards = getField(activity,"hubCardSlots");
            assertTrue(cards.get(dev.deviceId).performLongClick());
            View device = getField(activity,"popoverCard");
            assertNotNull(find(device, "设备详情"));
            assertNotNull(find(device, "移除设备"));
            assertNull(find(device, "更新中心"));
            assertFalse((boolean)getField(activity, "scanning"));
        }
    }

    @Test public void hubSummarizesOnlyMultipleDevicesAndKeepsSingleCardStableWhileScanning() {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            DeviceStore store = new DeviceStore(activity);
            setField(activity, "store", store);
            callInstanceMethod(activity, "initThemeColors");
            callInstanceMethod(activity, "buildUi");
            ViewGroup hub = getField(activity, "hubView");
            ViewGroup header = (ViewGroup) hub.getChildAt(0);
            View status = getField(activity, "hubStatusRow");
            assertNotNull(find(header, "未发现设备"));
            int top = measureHubContentTop(hub);
            View title = find(header, "LegadoBox");
            int titleY = ((View)title.getParent()).getTop() + title.getTop();
            assertTrue(status.getLeft() >= title.getRight());

            DiscoveredDevice first = new DiscoveredDevice();
            first.deviceId = "one";
            store.upsertDiscovered(first, false);
            callInstanceMethod(activity, "renderHubList");
            assertEquals(View.GONE, status.getVisibility());
            assertNotNull(find(hub, "离线"));
            assertEquals(top, measureHubContentTop(hub));
            assertEquals(titleY, ((View)title.getParent()).getTop() + title.getTop());
            assertEquals(header.getChildAt(1).getTop() + header.getChildAt(1).getHeight() / 2,
                    ((View)title.getParent()).getTop() + title.getTop() + title.getHeight() / 2, 1);
            setField(activity, "scanning", true);
            callInstanceMethod(activity, "renderHubList");
            assertEquals(top, measureHubContentTop(hub));
            assertEquals(View.VISIBLE, status.getVisibility());
            assertTrue(status.getLeft() >= title.getRight());
            assertEquals(titleY, ((View)title.getParent()).getTop() + title.getTop());
            assertNotNull(find(header, "查找中"));

            Map<String,DiscoveredDevice> online = getField(activity, "onlineMap");
            online.put(first.deviceId, first);
            callInstanceMethod(activity, "finishHubDiscovery");
            assertEquals(top, measureHubContentTop(hub));
            assertEquals(View.GONE, status.getVisibility());
            assertNotNull(find(hub, "待绑定"));
            first.requirePin = false;
            callInstanceMethod(activity, "renderHubList");
            assertNotNull(find(hub, "在线"));
            first.legadoRunning = true;
            callInstanceMethod(activity, "renderHubList");
            assertNotNull(find(hub, "阅读中"));
            assertEquals(View.GONE, status.getVisibility());

            DiscoveredDevice second = new DiscoveredDevice();
            second.deviceId = "two";
            store.upsertDiscovered(second, false);
            callInstanceMethod(activity, "renderHubList");
            assertEquals(View.VISIBLE, status.getVisibility());
            assertNotNull(find(header, "1 在线\n1 离线"));
            assertEquals(top, measureHubContentTop(hub));
            assertEquals(titleY, ((View)title.getParent()).getTop() + title.getTop());
            assertTrue(status.getLeft() >= title.getRight());
            online.put(second.deviceId, second);
            callInstanceMethod(activity, "renderHubList");
            assertNotNull(find(header, "2 在线"));
            online.clear();
            callInstanceMethod(activity, "renderHubList");
            assertNotNull(find(header, "2 离线"));
        }
    }

    private static int measureHubContentTop(ViewGroup hub) {
        hub.measure(View.MeasureSpec.makeMeasureSpec(360, View.MeasureSpec.EXACTLY),
                View.MeasureSpec.makeMeasureSpec(780, View.MeasureSpec.EXACTLY));
        hub.layout(0, 0, 360, 780);
        return hub.getChildAt(1).getTop();
    }

    @Test public void deviceCardsKeepTheirWidthAndHaveSpaceForShadowsInsideTheViewport() {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            DeviceStore store = new DeviceStore(activity);
            DiscoveredDevice dev = new DiscoveredDevice();
            dev.deviceId = "card-shadow";
            dev.deviceAlias = "Kindle";
            store.upsertDiscovered(dev, false);
            setField(activity, "store", store);
            callInstanceMethod(activity, "initThemeColors");
            callInstanceMethod(activity, "buildUi");
            setField(activity, "insetLeftPx", 12);
            setField(activity, "insetRightPx", 4);
            callInstanceMethod(activity, "applyContainerInsets");
            ViewGroup hub = getField(activity, "hubView");
            ViewGroup list = getField(activity, "hubListContainer");
            for (boolean grid : new boolean[] {false, true}) {
                setField(activity, "shelfLayoutMode", grid);
                callInstanceMethod(activity, "renderHubList");
                hub.measure(View.MeasureSpec.makeMeasureSpec(360, View.MeasureSpec.EXACTLY),
                        View.MeasureSpec.makeMeasureSpec(780, View.MeasureSpec.EXACTLY));
                hub.layout(0, 0, 360, 780);
                View card = list.getChildAt(0);
                assertEquals(360 - 12 - 4, list.getWidth());
                assertEquals(16, card.getLeft());
                assertEquals(16, list.getWidth() - card.getRight());
                assertFalse(list.getClipToPadding());
                assertEquals(1f, card.getElevation(), 0f);
            }
        }
    }

    @Test public void lateDiscoveryCannotRebindCardsAfterDestruction() {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            DeviceStore store = new DeviceStore(activity);
            DiscoveredDevice dev = new DiscoveredDevice();
            dev.deviceId = "late-scan";
            dev.recentBookName = "呼兰河传";
            store.upsertDiscovered(dev, false);
            setField(activity, "store", store);
            callInstanceMethod(activity, "initThemeColors");
            callInstanceMethod(activity, "buildUi");
            ViewGroup list = getField(activity, "hubListContainer");
            View title = find(list, "在读《呼兰河传》");
            assertNotNull(title);
            assertEquals(1, ((ViewGroup) title.getParent()).getChildCount());
            View card = list.getChildAt(0);
            activity.onDestroy();
            assertTrue(((java.util.concurrent.ExecutorService)getField(activity, "bgExecutor")).isShutdown());
            callInstanceMethod(activity, "finishHubDiscovery");
            callInstanceMethod(activity, "renderHubList");
            callInstanceMethod(activity, "startDiscovery", ClassParameter.from(boolean.class,false));
            assertSame(card, list.getChildAt(0));
            assertFalse((boolean)getField(activity,"scanning"));
        }
    }

    @Test public void hubPullRefreshOnlyOnCommittedVerticalDragAtTop() {
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            setField(activity, "store", new DeviceStore(activity));
            callInstanceMethod(activity, "initThemeColors");
            callInstanceMethod(activity, "buildUi");
            PullToRefreshLayout pull = getField(activity,"hubPull");
            int[] runs = {0};
            pull.setOnRefreshListener(() -> runs[0]++);
            pull.measure(View.MeasureSpec.makeMeasureSpec(320, View.MeasureSpec.EXACTLY),
                    View.MeasureSpec.makeMeasureSpec(560, View.MeasureSpec.EXACTLY));
            pull.layout(0,0,320,560);
            drag(pull, 0, 80, MotionEvent.ACTION_UP);
            drag(pull, 140, 25, MotionEvent.ACTION_UP);
            drag(pull, 0, 220, MotionEvent.ACTION_MOVE);
            View content = getField(pull, "contentView");
            assertTrue(content.getTranslationY() > 0f);
            assertEquals(0f, content.getElevation(), 0f);
            MotionEvent cancel = MotionEvent.obtain(0, 110, MotionEvent.ACTION_CANCEL, 120, 480, 0);
            pull.dispatchTouchEvent(cancel);
            cancel.recycle();
            assertEquals(0, runs[0]);
            drag(pull, 0, 220, MotionEvent.ACTION_UP);
            assertEquals(1, runs[0]);
        }
    }

    private static void drag(View target, int dx, int dy, int end) {
        for (int i = 0; i <= 6; i++) {
            int action = i == 0 ? MotionEvent.ACTION_DOWN : i == 6 ? end : MotionEvent.ACTION_MOVE;
            MotionEvent event = MotionEvent.obtain(0, i * 16, action,
                    120 + dx * i / 6f, 260 + dy * i / 6f, 0);
            target.dispatchTouchEvent(event);
            event.recycle();
        }
    }

    private void checkOfflineEntry(boolean grid) {
        // Build the hub without onCreate's LAN discovery and update checks.
        try (var controller = Robolectric.buildActivity(MainActivity.class)) {
            MainActivity activity = controller.get();
            DeviceStore store = new DeviceStore(activity);
            DiscoveredDevice saved = new DiscoveredDevice();
            saved.deviceId = "offline-test";
            saved.deviceAlias = "我的书房";
            saved.ip = "192.0.2.7";
            saved.requirePin = true;
            store.upsertDiscovered(saved, false);
            long seen = store.findById(saved.deviceId).lastSeenUnix;
            setField(activity, "store", store);
            setField(activity, "shelfLayoutMode", grid);
            callInstanceMethod(activity, "initThemeColors");
            callInstanceMethod(activity, "buildUi");
            View root = getField(activity, "hubListContainer");
            assertNull(find(root, "远程启动"));
            assertNull(find(root, "进入 ›"));
            assertNull(find(root, "›"));
            View button = find(root, saved.deviceAlias);
            assertNotNull(button);
            while (!button.isClickable()) button = (View) button.getParent();
            assertTrue(button.performClick());
            assertFalse((boolean) getField(activity, "activeDeviceOnline"));
            OfflineBoxView local = getField(activity, "webView");
            assertTrue(Shadows.shadowOf(local).getLastLoadedUrl().endsWith("/#status"));
            assertTrue(local.getSettings().getBlockNetworkLoads());
            assertFalse(local.getSettings().getAllowFileAccess());
            assertEquals(seen, store.findById(saved.deviceId).lastSeenUnix);
            assertTrue(store.getLastUsedDeviceId().isEmpty());
        }
    }
}
