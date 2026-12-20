package cn.legadobox.companion;

import static org.junit.Assert.*;
import static org.robolectric.util.ReflectionHelpers.*;
import android.net.Uri;
import android.view.View;
import android.view.ViewGroup;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebViewClient;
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
        OfflineBoxView view = new OfflineBoxView(ctx, dev, () -> {}, () -> {}, libJson, id -> {});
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
            View button = find(root, grid ? saved.deviceAlias : "进入 ›");
            assertNotNull(button);
            while (!button.isClickable()) button = (View) button.getParent();
            assertTrue(button.performClick());
            assertFalse((boolean) getField(activity, "activeDeviceOnline"));
            OfflineBoxView local = getField(activity, "webView");
            assertTrue(local.getSettings().getBlockNetworkLoads());
            assertFalse(local.getSettings().getAllowFileAccess());
            assertEquals(seen, store.findById(saved.deviceId).lastSeenUnix);
            assertTrue(store.getLastUsedDeviceId().isEmpty());
        }
    }
}
