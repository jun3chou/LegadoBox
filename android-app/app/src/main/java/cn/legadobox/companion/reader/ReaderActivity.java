package cn.legadobox.companion.reader;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.res.AssetManager;
import android.graphics.Color;
import android.graphics.Insets;
import android.graphics.Rect;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.Uri;
import android.os.BatteryManager;
import android.os.Build;
import android.os.Bundle;
import android.provider.Settings;
import android.util.Log;
import android.view.ActionMode;
import android.view.HapticFeedbackConstants;
import android.view.KeyEvent;
import android.view.Menu;
import android.view.MenuItem;
import android.view.View;
import android.view.ViewGroup;
import android.view.ViewParent;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.webkit.JavascriptInterface;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.widget.Toast;
import cn.legadobox.companion.R;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.CachedFont;
import cn.legadobox.companion.reader.ReaderModels.ChapterEntry;
import cn.legadobox.companion.reader.ReaderModels.ReaderAnnotation;
import cn.legadobox.companion.reader.ReaderModels.ReaderSettings;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
import cn.legadobox.companion.reader.ReaderModels.SyncConflict;
import cn.legadobox.companion.reader.ReaderModels.SyncResult;
import cn.legadobox.companion.store.DeviceStore;
import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.PrintWriter;
import java.io.StringWriter;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.JSONArray;
import org.json.JSONObject;

public final class ReaderActivity extends Activity {
    public static final String EXTRA_DEVICE_ID = "device_id";
    public static final String EXTRA_BOOK_ID = "book_id";
    public static final String EXTRA_DEVICE_IP = "device_ip";
    public static final String EXTRA_DEVICE_PORT = "device_port";
    public static final String EXTRA_CLIENT_TOKEN = "client_token";
    public static final String EXTRA_DEVICE_NAME = "device_name";
    public static final String EXTRA_ONLINE = "online";

    private WebView webView;
    private LocalLibraryStore libraryStore;
    private DeviceStore deviceStore;
    private ReaderSyncManager syncManager;
    private ExecutorService bgExecutor;

    private String deviceId;
    private String bookId;
    private String deviceIp;
    private int devicePort;
    private String clientToken;
    private String deviceName;

    private volatile CachedBookMeta bookMeta;
    private File bookFile;
    private ReaderSettings currentSettings;
    private boolean hudVisible = false;
    private volatile float currentBrightness = -1f;
    private FrameLayout rootLayout;
    private volatile boolean webPageReady = false;
    private int insetTopPx = 0;
    private int insetBottomPx = 0;
    private boolean launchedOnline = false;

    @SuppressLint("SetJavaScriptEnabled")
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        Intent intent = getIntent();
        deviceId = strExtra(intent, EXTRA_DEVICE_ID);
        bookId = strExtra(intent, EXTRA_BOOK_ID);
        deviceIp = strExtra(intent, EXTRA_DEVICE_IP);
        devicePort = intent != null ? intent.getIntExtra(EXTRA_DEVICE_PORT, 9527) : 9527;
        clientToken = strExtra(intent, EXTRA_CLIENT_TOKEN);
        deviceName = strExtra(intent, EXTRA_DEVICE_NAME);
        launchedOnline = intent != null && intent.getBooleanExtra(EXTRA_ONLINE, !deviceIp.isEmpty());

        libraryStore = new LocalLibraryStore(getApplicationContext());
        deviceStore = new DeviceStore(getApplicationContext());
        bgExecutor = Executors.newSingleThreadExecutor();

        if ((deviceIp.isEmpty() || clientToken.isEmpty()) && !deviceId.isEmpty()) {
            BoundDevice bound = deviceStore.findById(deviceId);
            if (bound != null) {
                if (deviceIp.isEmpty() && bound.lastIp != null) deviceIp = bound.lastIp;
                if (devicePort <= 0 && bound.port > 0) devicePort = bound.port;
                if (clientToken.isEmpty() && bound.clientToken != null) clientToken = bound.clientToken;
                if (deviceName.isEmpty()) deviceName = bound.displayName();
            }
        }
        String phoneName = Build.MODEL != null && !Build.MODEL.trim().isEmpty() ? Build.MODEL.trim() : "Android";
        syncManager = new ReaderSyncManager(libraryStore, deviceStore.getOrCreateClientKey(), phoneName);

        bookMeta = libraryStore.getBookMeta(deviceId, bookId);
        bookFile = libraryStore.getBookFileIfPresent(deviceId, bookId);
        currentSettings = libraryStore.getSettings();

        if (bookMeta == null || bookFile == null) {
            Toast.makeText(this, "本地书籍缓存缺失，请重新缓存", Toast.LENGTH_SHORT).show();
            finish();
            return;
        }

        try {
            final FrameLayout root = new FrameLayout(this);
            rootLayout = root;
            root.setOnApplyWindowInsetsListener((v, insets) -> {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    Insets bars = insets.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout());
                    insetTopPx = bars.top;
                    insetBottomPx = bars.bottom;
                } else {
                    insetTopPx = insets.getSystemWindowInsetTop();
                    insetBottomPx = insets.getSystemWindowInsetBottom();
                }
                pushSafeAreaInsetsToWeb();
                return insets;
            });
            webView = new ReaderWebView(this);
            WebSettings ws = webView.getSettings();
            ws.setJavaScriptEnabled(true);
            ws.setDomStorageEnabled(true);
            ws.setAllowFileAccess(false);
            ws.setAllowContentAccess(false);
            ws.setBlockNetworkLoads(true);
            webView.addJavascriptInterface(new ReaderBridge(), "BoxReader");
            webView.setWebChromeClient(new WebChromeClient());
            webView.setWebViewClient(new WebViewClient() {
                @Override
                public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
                    if (request == null || request.getUrl() == null) {
                        return new WebResourceResponse("text/plain", "UTF-8", 403, "Forbidden", null, new ByteArrayInputStream(new byte[0]));
                    }
                    Uri uri = request.getUrl();
                    if (!"GET".equals(request.getMethod()) || !"https".equals(uri.getScheme()) || !"reader.local".equals(uri.getHost())) {
                        return new WebResourceResponse("text/plain", "UTF-8", 403, "Forbidden", null, new ByteArrayInputStream(new byte[0]));
                    }
                    String path = uri.getPath();
                    if (path == null) path = "/";
                    try {
                        AssetManager assets = getAssets();
                        if ("/reader.html".equals(path) || "/".equals(path)) {
                            return new WebResourceResponse("text/html", "UTF-8", assets.open("reader/reader.html"));
                        }
                        if ("/reader.css".equals(path)) {
                            return new WebResourceResponse("text/css", "UTF-8", assets.open("reader/reader.css"));
                        }
                        if ("/reader.js".equals(path)) {
                            return new WebResourceResponse("application/javascript", "UTF-8", assets.open("reader/reader.js"));
                        }
                        if (path.startsWith("/book-res/")) {
                            CachedBookMeta meta = bookMeta;
                            if (meta != null && "epub".equalsIgnoreCase(meta.format) && bookFile != null) {
                                // uri.getPath() is already URL-decoded by Android Uri.
                                String relPath = path.substring("/book-res/".length());
                                byte[] data = LocalBookEngine.openEpubResourceDecoded(bookFile, relPath);
                                if (data != null) {
                                    String mime = LocalBookEngine.guessMimeType(relPath);
                                    return new WebResourceResponse(mime, "UTF-8", new ByteArrayInputStream(data));
                                }
                            }
                        }
                        if (path.startsWith("/fonts/")) {
                            // uri.getPath() is already URL-decoded by Android Uri.
                            String fontName = path.substring("/fonts/".length());
                            File fontFile = libraryStore.getFontFile(fontName);
                            if (fontFile != null) {
                                InputStream fis = new FileInputStream(fontFile);
                                return new WebResourceResponse(LocalBookEngine.guessMimeType(fontName), null, fis);
                            }
                        }
                    } catch (Throwable t) {
                        Log.w("LBReader", "intercept failed: " + uri, t);
                    }
                    return new WebResourceResponse("text/plain", "UTF-8", 404, "Not Found", null, new ByteArrayInputStream(new byte[0]));
                }

                @Override
                public void onPageFinished(WebView view, String url) {
                    webPageReady = true;
                    pushSafeAreaInsetsToWeb();
                }
            });

            root.addView(webView, new FrameLayout.LayoutParams(
                    FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));
            setContentView(root);
            applyThemeFlags(currentSettings);
            root.post(() -> {
                if (!isFinishing() && !isDestroyed()) {
                    applySystemUi(false);
                }
            });
            webView.loadUrl("https://reader.local/reader.html");
        } catch (Throwable t) {
            Log.e("LBReader", "ReaderActivity onCreate failed", t);
            recordReaderLaunchError(t);
            Toast.makeText(this, "打开阅读器失败：" + t.getClass().getSimpleName(), Toast.LENGTH_LONG).show();
            finish();
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (webView != null) {
            webView.onResume();
        }
    }

    @Override
    public boolean onKeyDown(int keyCode, KeyEvent event) {
        if (currentSettings != null && currentSettings.volumeTurn && webView != null) {
            if (keyCode == KeyEvent.KEYCODE_VOLUME_UP) {
                webView.evaluateJavascript("window.onBoxReaderVolumeKey && window.onBoxReaderVolumeKey('prev');", null);
                return true;
            }
            if (keyCode == KeyEvent.KEYCODE_VOLUME_DOWN) {
                webView.evaluateJavascript("window.onBoxReaderVolumeKey && window.onBoxReaderVolumeKey('next');", null);
                return true;
            }
        }
        return super.onKeyDown(keyCode, event);
    }

    @Override
    public void onBackPressed() {
        if (webView != null) {
            webView.evaluateJavascript("typeof window.onBoxReaderBack==='function'?(window.onBoxReaderBack(),'1'):'0'", val -> {
                if (!"\"1\"".equals(val) && !isFinishing() && !isDestroyed()) {
                    finish();
                }
            });
        } else {
            super.onBackPressed();
        }
    }

    @Override
    protected void onPause() {
        super.onPause();
        final WebView wv = webView;
        if (wv != null) {
            wv.evaluateJavascript("window.onBoxReaderFlush && window.onBoxReaderFlush();", value -> {
                if (wv == webView) {
                    wv.onPause();
                }
            });
        }
        final DiscoveredDevice dev = buildOnlineDevice();
        if (launchedOnline && dev != null && bookMeta != null && syncManager != null && bgExecutor != null && !bgExecutor.isShutdown()) {
            try {
                bgExecutor.submit(() -> syncManager.syncBookWithKindle(dev, clientToken, bookId, null));
            } catch (Throwable ignored) {
            }
        }
    }

    @Override
    @SuppressWarnings("deprecation")
    public void finish() {
        super.finish();
        overridePendingTransition(R.anim.remote_parent_in, R.anim.remote_exit);
    }

    @Override
    protected void onDestroy() {
        if (webView != null) {
            try {
                ViewParent parent = webView.getParent();
                if (parent instanceof ViewGroup) {
                    ((ViewGroup) parent).removeView(webView);
                }
                webView.destroy();
            } catch (Throwable ignored) {
            }
            webView = null;
        }
        if (bgExecutor != null) {
            bgExecutor.shutdownNow();
        }
        super.onDestroy();
    }

    private void recordReaderLaunchError(Throwable t) {
        try {
            File dir = libraryStore != null ? libraryStore.getRootDir() : new File(getFilesDir(), "reader_library");
            if (!dir.exists()) dir.mkdirs();
            StringWriter sw = new StringWriter();
            t.printStackTrace(new PrintWriter(sw));
            try (FileOutputStream fos = new FileOutputStream(new File(dir, "last_reader_error.txt"))) {
                fos.write(sw.toString().getBytes(StandardCharsets.UTF_8));
            }
        } catch (Throwable ignored) {
        }
    }

    private DiscoveredDevice buildOnlineDevice() {
        if (deviceIp == null || deviceIp.trim().isEmpty()) return null;
        DiscoveredDevice d = new DiscoveredDevice();
        d.deviceId = deviceId;
        d.deviceName = deviceName.isEmpty() ? "Kindle" : deviceName;
        d.ip = deviceIp;
        d.port = devicePort > 0 ? devicePort : 9527;
        return d;
    }

    private int toDp(int px) {
        float density = getResources().getDisplayMetrics().density;
        return density > 0f ? Math.round(px / density) : 0;
    }

    private void pushSafeAreaInsetsToWeb() {
        if (webView != null && webPageReady) {
            final int topDp = toDp(insetTopPx);
            final int botDp = toDp(insetBottomPx);
            webView.evaluateJavascript(
                    "document.documentElement.style.setProperty('--rb-safe-top','" + topDp + "px');"
                            + "document.documentElement.style.setProperty('--rb-safe-bottom','" + botDp + "px');",
                    null
            );
        }
    }

    @SuppressWarnings("deprecation")
    private void applyThemeFlags(ReaderSettings settings) {
        if (settings == null || getWindow() == null) return;
        try {
            if (settings.keepScreenOn) {
                getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
            } else {
                getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
            }
            boolean dark = "dark".equals(settings.theme);
            int bg = Color.parseColor(dark ? "#0C0E12" : ("sepia".equals(settings.theme) ? "#F4ECE0" : ("green".equals(settings.theme) ? "#E4EFE6" : "#FAF9F6")));
            getWindow().setStatusBarColor(Color.TRANSPARENT);
            getWindow().setNavigationBarColor(Color.TRANSPARENT);
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                getWindow().setNavigationBarContrastEnforced(false);
                getWindow().setStatusBarContrastEnforced(false);
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                getWindow().setDecorFitsSystemWindows(false);
            }
            if (rootLayout != null) rootLayout.setBackgroundColor(bg);
            if (webView != null) webView.setBackgroundColor(bg);
            applySystemBarAppearance(!dark);
        } catch (Throwable ignored) {
        }
    }

    @SuppressWarnings("deprecation")
    private void applySystemBarAppearance(boolean lightBars) {
        try {
            View decor = getWindow() != null ? getWindow().getDecorView() : null;
            if (decor == null) return;
            if (Build.VERSION.SDK_INT >= 30) {
                WindowInsetsController ctrl = decor.getWindowInsetsController();
                if (ctrl != null) {
                    int mask = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
                    ctrl.setSystemBarsAppearance(lightBars ? mask : 0, mask);
                }
            } else if (Build.VERSION.SDK_INT >= 23) {
                int flags = decor.getSystemUiVisibility();
                if (lightBars) flags |= View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
                else flags &= ~View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
                decor.setSystemUiVisibility(flags);
            }
        } catch (Throwable ignored) {
        }
    }

    private void applySystemUi(boolean showBars) {
        hudVisible = showBars;
        try {
            View decor = getWindow() != null ? getWindow().getDecorView() : null;
            if (decor != null && Build.VERSION.SDK_INT >= 30) {
                WindowInsetsController ctrl = decor.getWindowInsetsController();
                if (ctrl != null) {
                    if (showBars) {
                        ctrl.show(WindowInsets.Type.statusBars() | WindowInsets.Type.navigationBars());
                    } else {
                        ctrl.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                        ctrl.hide(WindowInsets.Type.statusBars());
                    }
                }
            }
        } catch (Throwable ignored) {
        }
    }

    private static String strExtra(Intent it, String key) {
        if (it == null) return "";
        String v = it.getStringExtra(key);
        return v != null ? v.trim() : "";
    }

    private final class ReaderBridge {
        @JavascriptInterface
        public String getInitData() {
            try {
                CachedBookMeta fresh = libraryStore.getBookMeta(deviceId, bookId);
                if (fresh != null) bookMeta = fresh;
                JSONObject res = new JSONObject();
                res.put("ok", true);
                res.put("bookId", bookMeta.bookId);
                res.put("name", bookMeta.name);
                res.put("author", bookMeta.author);
                res.put("format", bookMeta.format);
                res.put("online", launchedOnline && buildOnlineDevice() != null);

                JSONArray chArr = new JSONArray();
                for (ChapterEntry ch : bookMeta.chapters) chArr.put(ch.toJson());
                res.put("chapters", chArr);

                res.put("progress", (bookMeta.localProgress != null ? bookMeta.localProgress : bookMeta.baseProgress).toJson());

                JSONArray annArr = new JSONArray();
                for (ReaderAnnotation a : libraryStore.getAnnotations(deviceId, bookId)) {
                    if (!a.deleted) annArr.put(a.toJson());
                }
                res.put("annotations", annArr);
                res.put("settings", currentSettings.toJson());

                JSONArray fontArr = new JSONArray();
                for (CachedFont f : libraryStore.listCachedFonts()) fontArr.put(f.toJson());
                res.put("fonts", fontArr);

                long totalSec = 0L;
                Map<String, Long> rt = libraryStore.getBookReadingTime(deviceId, bookId);
                for (Long v : rt.values()) {
                    if (v != null && v > 0) totalSec += v;
                }
                res.put("bookReadingSec", totalSec);
                res.put("safeTopDp", toDp(insetTopPx));
                res.put("safeBottomDp", toDp(insetBottomPx));
                res.put("brightness", getBrightness());
                res.put("deviceStatus", readDeviceStatusJson());
                return res.toString();
            } catch (Exception e) {
                return "{\"ok\":false,\"error\":\"初始化失败\"}";
            }
        }

        @JavascriptInterface
        public String loadChapter(int index) {
            try {
                LocalBookEngine.ChapterContent content = LocalBookEngine.loadChapter(bookMeta, bookFile, index);
                JSONObject o = new JSONObject();
                o.put("ok", true);
                o.put("index", content.index);
                o.put("title", content.title);
                o.put("html", content.html);
                o.put("isEpub", content.isEpub);
                return o.toString();
            } catch (Exception e) {
                JSONObject o = new JSONObject();
                try {
                    o.put("ok", false);
                    o.put("error", e.getMessage() != null ? e.getMessage() : "加载章节失败");
                } catch (Exception ignored) {
                }
                return o.toString();
            }
        }

        @JavascriptInterface
        public void saveProgress(String chapter, int chapterIndex, long offset, String context, boolean finished) {
            try {
                long now = System.currentTimeMillis() / 1000L;
                ReadingProgress p = new ReadingProgress(chapter, chapterIndex, offset, context, finished, now);
                libraryStore.saveLocalProgress(deviceId, bookId, p);
            } catch (Throwable ignored) {
            }
        }

        @JavascriptInterface
        public String saveAnnotation(String id, String kind, String chapter, String quote, String note, long start, long end) {
            try {
                long now = System.currentTimeMillis() / 1000L;
                String cleanId = (id != null && !id.trim().isEmpty()) ? id.trim() : ("m_" + System.currentTimeMillis());
                ReaderAnnotation ann = new ReaderAnnotation(cleanId, kind, chapter, quote, note, start, end, now, false);
                List<ReaderAnnotation> all = libraryStore.upsertAnnotation(deviceId, bookId, ann);
                return toActiveAnnJsonArray(all);
            } catch (Throwable ignored) {
                return "[]";
            }
        }

        @JavascriptInterface
        public String deleteAnnotation(String id) {
            try {
                List<ReaderAnnotation> all = libraryStore.deleteAnnotation(deviceId, bookId, id);
                return toActiveAnnJsonArray(all);
            } catch (Throwable ignored) {
                return "[]";
            }
        }

        @JavascriptInterface
        public void recordReadingSeconds(int seconds) {
            try {
                if (seconds > 0) {
                    libraryStore.addReadingSeconds(deviceId, bookId, seconds);
                }
            } catch (Throwable ignored) {
            }
        }

        @JavascriptInterface
        public void saveSettings(final String json) {
            try {
                ReaderSettings next = ReaderSettings.fromJson(new JSONObject(json));
                currentSettings = next;
                libraryStore.saveSettings(next);
                runOnUiThread(() -> {
                    if (!isFinishing() && !isDestroyed()) applyThemeFlags(next);
                });
            } catch (Throwable ignored) {
            }
        }

        @JavascriptInterface
        public void listKindleFonts() {
            if (bgExecutor == null || bgExecutor.isShutdown()) return;
            try {
                bgExecutor.submit(() -> {
                    List<CachedFont> fonts = syncManager.fetchKindleFonts(buildOnlineDevice(), clientToken);
                    JSONArray arr = new JSONArray();
                    for (CachedFont f : fonts) {
                        try { arr.put(f.toJson()); } catch (Exception ignored) {}
                    }
                    final String js = "window.onBoxReaderFontsLoaded && window.onBoxReaderFontsLoaded(" + arr.toString() + ");";
                    runOnUiThread(() -> {
                        if (webView != null && !isFinishing() && !isDestroyed()) webView.evaluateJavascript(js, null);
                    });
                });
            } catch (Throwable ignored) {
            }
        }

        @JavascriptInterface
        public void downloadKindleFont(final String fontName) {
            if (bgExecutor == null || bgExecutor.isShutdown()) return;
            try {
                bgExecutor.submit(() -> {
                    boolean ok = syncManager.downloadKindleFont(buildOnlineDevice(), clientToken, fontName);
                    final String js = "window.onBoxReaderFontReady && window.onBoxReaderFontReady("
                            + JSONObject.quote(fontName != null ? fontName : "") + "," + ok + ");";
                    runOnUiThread(() -> {
                        if (webView != null && !isFinishing() && !isDestroyed()) webView.evaluateJavascript(js, null);
                    });
                });
            } catch (Throwable ignored) {
            }
        }

        @JavascriptInterface
        public void syncNow(final String resolution) {
            if (bgExecutor == null || bgExecutor.isShutdown()) return;
            try {
                bgExecutor.submit(() -> {
                    String resArg = (resolution != null && !resolution.trim().isEmpty()) ? resolution.trim() : null;
                    SyncResult r = syncManager.syncBookWithKindle(buildOnlineDevice(), clientToken, bookId, resArg);
                    JSONObject out = new JSONObject();
                    try {
                        out.put("ok", r.ok);
                        out.put("legadoRunning", r.legadoRunning);
                        out.put("needsAuth", r.needsAuth);
                        out.put("message", r.message);
                        out.put("readingTimeDeltaSec", r.readingTimeDeltaSec);
                        if (r.conflict != null) {
                            SyncConflict c = r.conflict;
                            JSONObject co = new JSONObject();
                            co.put("bookName", c.bookName);
                            co.put("localChapterTitle", c.localChapterTitle);
                            co.put("remoteChapterTitle", c.remoteChapterTitle);
                            co.put("localPct", c.localPct);
                            co.put("remotePct", c.remotePct);
                            co.put("localProgress", c.localProgress.toJson());
                            co.put("remoteProgress", c.remoteProgress.toJson());
                            out.put("conflict", co);
                        }
                        if (r.ok) {
                            CachedBookMeta fresh = libraryStore.getBookMeta(deviceId, bookId);
                            if (fresh != null) {
                                bookMeta = fresh;
                                out.put("progress", fresh.localProgress.toJson());
                            }
                            JSONArray annArr = new JSONArray();
                            for (ReaderAnnotation a : libraryStore.getAnnotations(deviceId, bookId)) {
                                if (!a.deleted) annArr.put(a.toJson());
                            }
                            out.put("annotations", annArr);
                        }
                    } catch (Exception ignored) {
                    }
                    final String js = "window.onBoxReaderSyncResult && window.onBoxReaderSyncResult(" + out.toString() + ");";
                    runOnUiThread(() -> {
                        if (webView != null && !isFinishing() && !isDestroyed()) webView.evaluateJavascript(js, null);
                    });
                });
            } catch (Throwable ignored) {
            }
        }

        @JavascriptInterface
        public void setHudVisible(final boolean visible) {
            runOnUiThread(() -> {
                if (!isFinishing() && !isDestroyed()) applySystemUi(visible);
            });
        }

        @JavascriptInterface
        public float getBrightness() {
            if (currentBrightness >= 0f) return currentBrightness;
            try {
                int sys = Settings.System.getInt(getContentResolver(), Settings.System.SCREEN_BRIGHTNESS);
                return Math.max(0.05f, Math.min(1f, sys / 255f));
            } catch (Throwable e) {
                return 0.5f;
            }
        }

        @JavascriptInterface
        public void setBrightness(final float level) {
            final float clamped = Math.max(0.02f, Math.min(1.0f, level));
            currentBrightness = clamped;
            runOnUiThread(() -> {
                try {
                    if (isFinishing() || isDestroyed() || getWindow() == null) return;
                    WindowManager.LayoutParams lp = getWindow().getAttributes();
                    lp.screenBrightness = clamped;
                    getWindow().setAttributes(lp);
                } catch (Throwable ignored) {
                }
            });
        }

        @JavascriptInterface
        public String getDeviceStatus() {
            return readDeviceStatusJson().toString();
        }

        @JavascriptInterface
        public String loadEpubResourceText(final String zipPath) {
            try {
                CachedBookMeta meta = bookMeta;
                if (meta == null || !"epub".equalsIgnoreCase(meta.format) || bookFile == null || zipPath == null) {
                    return "";
                }
                byte[] data = LocalBookEngine.openEpubResourceDecoded(bookFile, zipPath);
                return data != null ? new String(data, StandardCharsets.UTF_8) : "";
            } catch (Throwable ignored) {
                return "";
            }
        }

        @JavascriptInterface
        public boolean copyText(final String text) {
            try {
                if (text == null || text.isEmpty()) return false;
                ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
                if (cm != null) {
                    cm.setPrimaryClip(ClipData.newPlainText("LegadoBox", text));
                    return true;
                }
            } catch (Throwable ignored) {
            }
            return false;
        }

        @JavascriptInterface
        public void hapticTick() {
            runOnUiThread(() -> {
                try {
                    View v = webView != null ? webView : rootLayout;
                    if (v != null) {
                        int flag = Build.VERSION.SDK_INT >= 34
                                ? HapticFeedbackConstants.SEGMENT_FREQUENT_TICK
                                : HapticFeedbackConstants.CLOCK_TICK;
                        v.performHapticFeedback(flag);
                    }
                } catch (Throwable ignored) {
                }
            });
        }

        @JavascriptInterface
        public void closeReader() {
            runOnUiThread(() -> {
                if (!isFinishing() && !isDestroyed()) {
                    setResult(RESULT_OK);
                    finish();
                }
            });
        }
    }

    private JSONObject readDeviceStatusJson() {
        JSONObject obj = new JSONObject();
        int batteryPct = -1;
        boolean charging = false;
        boolean wifi = false;
        boolean connected = false;
        try {
            Intent bat = registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
            if (bat != null) {
                int level = bat.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
                int scale = bat.getIntExtra(BatteryManager.EXTRA_SCALE, -1);
                if (level >= 0 && scale > 0) {
                    batteryPct = Math.max(0, Math.min(100, (level * 100) / scale));
                }
                int status = bat.getIntExtra(BatteryManager.EXTRA_STATUS, -1);
                charging = status == BatteryManager.BATTERY_STATUS_CHARGING
                        || status == BatteryManager.BATTERY_STATUS_FULL;
            }
        } catch (Throwable ignored) {
        }
        try {
            ConnectivityManager cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm != null) {
                Network net = cm.getActiveNetwork();
                NetworkCapabilities caps = net != null ? cm.getNetworkCapabilities(net) : null;
                if (caps != null) {
                    wifi = caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI);
                    connected = wifi || caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)
                            || caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET);
                }
            }
        } catch (Throwable ignored) {
        }
        try {
            obj.put("batteryPct", batteryPct);
            obj.put("charging", charging);
            obj.put("wifi", wifi);
            obj.put("connected", connected);
        } catch (Exception ignored) {
        }
        return obj;
    }

    private static String toActiveAnnJsonArray(List<ReaderAnnotation> list) {
        JSONArray arr = new JSONArray();
        for (ReaderAnnotation a : list) {
            if (!a.deleted) {
                try { arr.put(a.toJson()); } catch (Exception ignored) {}
            }
        }
        return arr.toString();
    }

    private static final class ReaderWebView extends WebView {
        ReaderWebView(Context context) {
            super(context);
        }

        @Override
        public ActionMode startActionMode(ActionMode.Callback callback) {
            return super.startActionMode(wrapEmptyActionMode(callback));
        }

        @Override
        public ActionMode startActionMode(ActionMode.Callback callback, int type) {
            return super.startActionMode(wrapEmptyActionMode(callback), type);
        }

        private static ActionMode.Callback wrapEmptyActionMode(final ActionMode.Callback orig) {
            return new ActionMode.Callback2() {
                @Override
                public boolean onCreateActionMode(ActionMode mode, Menu menu) {
                    if (orig != null) orig.onCreateActionMode(mode, menu);
                    if (menu != null) menu.clear();
                    return true;
                }

                @Override
                public boolean onPrepareActionMode(ActionMode mode, Menu menu) {
                    if (menu != null) menu.clear();
                    return false;
                }

                @Override
                public boolean onActionItemClicked(ActionMode mode, MenuItem item) {
                    return false;
                }

                @Override
                public void onDestroyActionMode(ActionMode mode) {
                    if (orig != null) orig.onDestroyActionMode(mode);
                }

                @Override
                public void onGetContentRect(ActionMode mode, View view, Rect outRect) {
                    if (outRect != null) outRect.set(0, 0, 0, 0);
                }
            };
        }
    }
}
