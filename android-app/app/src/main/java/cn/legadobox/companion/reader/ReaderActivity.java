package cn.legadobox.companion.reader;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.res.AssetManager;
import android.content.pm.ActivityInfo;
import android.content.res.Configuration;
import android.graphics.Canvas;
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
import android.os.Handler;
import android.os.Looper;
import android.os.PowerManager;
import android.os.SystemClock;
import android.provider.Settings;
import android.util.Log;
import android.view.ActionMode;
import android.view.DisplayCutout;
import android.view.HapticFeedbackConstants;
import android.view.KeyEvent;
import android.view.Menu;
import android.view.MenuItem;
import android.view.MotionEvent;
import android.view.VelocityTracker;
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
import cn.legadobox.companion.model.DeviceModels;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.net.LanDiscoveryEngine;
import cn.legadobox.companion.reader.ReaderModels.AiConfig;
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
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.ForkJoinPool;
import java.util.concurrent.atomic.AtomicBoolean;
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
    public static final String EXTRA_RESULT_BOOK_ID = "result_book_id";
    public static final String EXTRA_SKIP_EXIT_SYNC = "skip_exit_sync";

    private static final int PICK_BACKGROUND = 431;
    private ReaderBackground background;
    private boolean pickingBackground;
    private ReaderWebView webView;
    private PageCurlOverlayView curlOverlay;
    private LocalLibraryStore libraryStore;
    private DeviceStore deviceStore;
    private ReaderSyncManager syncManager;
    private ExecutorService bgExecutor;
    private ExecutorService netExecutor;
    private java.util.concurrent.Future<?> activeSearch;
    private volatile ReaderAiClient.ActiveStream activeAiStream;

    private String deviceId;
    private String bookId;
    private String deviceIp;
    private int devicePort;
    private String clientToken;
    private String deviceName;

    private volatile CachedBookMeta bookMeta;
    private volatile JSONObject txtSyncResult;
    private volatile long txtRevision;
    private File bookFile;
    private volatile ReaderSettings currentSettings;
    private boolean hudVisible = false;
    private volatile float currentBrightness = -1f;
    private FrameLayout rootLayout;
    private BookCoverTransition coverTransition;
    private volatile boolean webPageReady = false;
    private int insetTopPx = 0;
    private int insetBottomPx = 0;
    private int insetLeftPx, insetRightPx;
    private boolean launchedOnline = false;
    private boolean hasPausedOnce = false;
    private long lastAutoSyncMs = 0L;
    private volatile boolean closingFromReader = false;
    private volatile boolean skipExitSync = false;
    private static final long OFFLINE_PROBE_INTERVAL_MS = 15000L;
    private final Handler uiHandler = new Handler(Looper.getMainLooper());
    private volatile boolean isForeground = false;
    private final AtomicBoolean offlineProbeInFlight = new AtomicBoolean(false);
    private final Runnable offlineProbeRunnable = this::runOfflineProbe;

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
        lastAutoSyncMs = SystemClock.uptimeMillis();

        background = new ReaderBackground(getNoBackupFilesDir());
        libraryStore = LocalLibraryStore.shared(getApplicationContext());
        deviceStore = new DeviceStore(getApplicationContext());
        bgExecutor = Executors.newSingleThreadExecutor();
        netExecutor = Executors.newCachedThreadPool();

        if ((deviceIp.isEmpty() || clientToken.isEmpty()) && !deviceId.isEmpty()) {
            BoundDevice bound = deviceStore.findById(deviceId);
            if (bound != null) {
                if (deviceIp.isEmpty() && bound.lastIp != null) deviceIp = bound.lastIp;
                if (devicePort <= 0 && bound.port > 0) devicePort = bound.port;
                if (clientToken.isEmpty() && bound.clientToken != null) clientToken = bound.clientToken;
                if (deviceName.isEmpty()) deviceName = bound.displayName();
            }
        }
        syncManager = new ReaderSyncManager(libraryStore, deviceStore.getOrCreateClientKey(), resolvePhoneDeviceName());

        bookMeta = libraryStore.getBookMeta(deviceId, bookId);
        bookFile = libraryStore.getBookFileIfPresent(deviceId, bookId);
        currentSettings = libraryStore.getSettings();

        if (bookMeta == null || bookFile == null) {
            Toast.makeText(this, "本地书籍缓存缺失，请重新缓存", Toast.LENGTH_SHORT).show();
            finish();
            return;
        }

        try {
            applyReaderDirection(currentSettings);
            final FrameLayout root = new FrameLayout(this);
            rootLayout = root;
            if (savedInstanceState == null) coverTransition = BookCoverTransition.take(this, intent);
            root.setOnApplyWindowInsetsListener((v, insets) -> {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    Insets bars = insets.getInsetsIgnoringVisibility(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout());
                    insetTopPx = bars.top;
                    insetBottomPx = bars.bottom;
                    insetLeftPx = bars.left;
                    insetRightPx = bars.right;
                } else {
                    insetTopPx = insets.getSystemWindowInsetTop();
                    insetBottomPx = insets.getSystemWindowInsetBottom();
                    insetLeftPx = insets.getSystemWindowInsetLeft();
                    insetRightPx = insets.getSystemWindowInsetRight();
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                        DisplayCutout cutout = insets.getDisplayCutout();
                        if (cutout != null) {
                            insetTopPx = Math.max(insetTopPx, cutout.getSafeInsetTop());
                            insetBottomPx = Math.max(insetBottomPx, cutout.getSafeInsetBottom());
                            insetLeftPx = Math.max(insetLeftPx, cutout.getSafeInsetLeft());
                            insetRightPx = Math.max(insetRightPx, cutout.getSafeInsetRight());
                        }
                    }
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
                        if ("/background.js".equals(path)) {
                            return new WebResourceResponse("application/javascript", "UTF-8", assets.open("reader/background.js"));
                        }
                        if ("/mountains.webp".equals(path)) {
                            return new WebResourceResponse("image/webp", null, assets.open("reader/mountains.webp"));
                        }
                        if ("/background.jpg".equals(path) || "/background-preview.jpg".equals(path)) {
                            return new WebResourceResponse("image/jpeg", null, 200, "OK",
                                    java.util.Collections.singletonMap("Cache-Control", "no-store"),
                                    background.open("/background-preview.jpg".equals(path)));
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
                                Map<String, String> headers = new HashMap<>();
                                headers.put("Cache-Control", "public, max-age=31536000, immutable");
                                return new WebResourceResponse(LocalBookEngine.guessMimeType(fontName), null, 200, "OK", headers, fis);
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
                    if (coverTransition != null) {
                        view.postVisualStateCallback(0, new WebView.VisualStateCallback() {
                            @Override public void onComplete(long id) {
                                if (!isDestroyed() && !isFinishing()) coverTransition.showReader();
                            }
                        });
                    }
                }
            });

            root.addView(webView, new FrameLayout.LayoutParams(
                    FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));
            curlOverlay = new PageCurlOverlayView(this);
            curlOverlay.setCallback((seq, committed) -> {
                if (committed && curlOverlay != null) {
                    curlOverlay.hideNow(seq);
                }
                if (webView != null) {
                    webView.evaluateJavascript(
                            "window.__rbOnCurlFinish && window.__rbOnCurlFinish(" + seq + "," + committed + ");",
                            null);
                }
            });
            webView.setCurlOverlay(curlOverlay);
            root.addView(curlOverlay, new FrameLayout.LayoutParams(
                    FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));
            if (coverTransition == null) setContentView(root);
            else {
                coverTransition.setBackgroundColor(Color.BLACK);
                coverTransition.addView(root);
                setContentView(coverTransition);
            }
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
        isForeground = true;
        closingFromReader = false;
        skipExitSync = false;
        applySystemUi(false);
        if (webView != null) {
            webView.onResume();
        }
        if (webPageReady) {
            applyThemeFlags(currentSettings);
            webView.evaluateJavascript(
                    "window.onBoxReaderSystemThemeChanged && window.onBoxReaderSystemThemeChanged(" + isSystemDark() + ");",
                    null);
        }
        // The local picker is part of this reading session, not a book exit/reopen.
        if (pickingBackground) {
            pickingBackground = false;
            if (!launchedOnline) scheduleOfflineProbe(OFFLINE_PROBE_INTERVAL_MS);
            return;
        }
        if (hasPausedOnce && webPageReady && (launchedOnline || dualConfigured())) {
            long now = SystemClock.uptimeMillis();
            if (now - lastAutoSyncMs >= 3000L) {
                lastAutoSyncMs = now;
                dispatchSync(null, true);
            }
        }
        if (!launchedOnline) {
            scheduleOfflineProbe(4000L);
        }
    }

    @Override
    public void onWindowFocusChanged(boolean hasFocus) {
        super.onWindowFocusChanged(hasFocus);
        if (hasFocus) {
            applySystemUi(false);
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

    private void pickBackground() {
        if (isDestroyed() || isFinishing()) return;
        if (pickingBackground || !isForeground) {
            backgroundSelected(false);
            return;
        }
        Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT).setType("image/*")
                .addCategory(Intent.CATEGORY_OPENABLE).putExtra(Intent.EXTRA_LOCAL_ONLY, true);
        pickingBackground = true;
        try {
            startActivityForResult(intent, PICK_BACKGROUND);
        } catch (RuntimeException e) {
            pickingBackground = false;
            backgroundSelected(false);
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent result) {
        super.onActivityResult(requestCode, resultCode, result);
        if (requestCode != PICK_BACKGROUND) return;
        Uri uri = result == null ? null : result.getData();
        if (resultCode != RESULT_OK || uri == null) {
            if (webView != null) webView.evaluateJavascript("window.onReaderPhoto?.('cancel')", null);
            return;
        }
        bgExecutor.execute(() -> {
            boolean ok = background.prepare(getContentResolver(), uri);
            runOnUiThread(() -> backgroundSelected(ok));
        });
    }

    private void backgroundSelected(boolean ok) {
        if (webView == null || isDestroyed() || isFinishing()) return;
        webView.evaluateJavascript("window.onReaderPhoto?.('" + (ok ? "ready" : "error") + "')", null);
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
        isForeground = false;
        cancelOfflineProbe();
        if (pickingBackground && !isFinishing()) {
            if (webView != null) webView.onPause();
            return;
        }
        hasPausedOnce = true;
        final DiscoveredDevice dev = buildOnlineDevice();
        final ReaderSyncManager mgr = syncManager;
        final String tok = clientToken;
        final String bid = bookId;
        final Runnable submitExitSync = () -> {
            if (!skipExitSync && (launchedOnline || dualConfigured()) && bookMeta != null && mgr != null && bgExecutor != null && !bgExecutor.isShutdown()) {
                try {
                    bgExecutor.submit(() -> mgr.syncReader(deviceId,launchedOnline?dev:null,tok,bid,null,true));
                } catch (Throwable ignored) {
                }
            }
        };
        final WebView wv = webView;
        if (wv != null) {
            if (closingFromReader || isFinishing()) {
                // Returning to MainActivity: hand off exit sync to MainActivity.onActivityResult so it runs once and shows a unified toast.
                wv.evaluateJavascript("window.onBoxReaderFlush && window.onBoxReaderFlush();", value -> {
                    if (wv == webView) {
                        wv.onPause();
                    }
                });
            } else {
                wv.evaluateJavascript("window.onBoxReaderFlush && window.onBoxReaderFlush();", value -> {
                    if (wv == webView) {
                        wv.onPause();
                    }
                    submitExitSync.run();
                });
            }
        } else if (!closingFromReader && !isFinishing()) {
            submitExitSync.run();
        }
    }

    @Override
    @SuppressWarnings("deprecation")
    public void finish() {
        if (coverTransition != null && !isFinishing() && !isDestroyed()) {
            coverTransition.close(this::finishReader);
        } else finishReader();
    }

    @SuppressWarnings("deprecation")
    private void finishReader() {
        Intent res = new Intent();
        res.putExtra(EXTRA_RESULT_BOOK_ID, bookId != null ? bookId : "");
        res.putExtra(EXTRA_SKIP_EXIT_SYNC, skipExitSync);
        setResult(RESULT_OK, res);
        boolean fade = coverTransition != null ? !coverTransition.fitsWindow()
                : getResources().getConfiguration().orientation == Configuration.ORIENTATION_LANDSCAPE;
        super.finish();
        if (fade) overridePendingTransition(android.R.anim.fade_in, android.R.anim.fade_out);
        else if (coverTransition != null) overridePendingTransition(0, 0);
        else overridePendingTransition(R.anim.remote_parent_in, R.anim.remote_exit);
    }

    @Override
    protected void onStop() {
        super.onStop();
        if (curlOverlay != null) {
            curlOverlay.releaseBitmapsIfIdle();
        }
    }

    @Override
    protected void onDestroy() {
        isForeground = false;
        cancelOfflineProbe();
        if (curlOverlay != null) {
            curlOverlay.release();
            curlOverlay = null;
        }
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
        if (activeAiStream != null) {
            activeAiStream.cancel();
            activeAiStream = null;
        }
        if (netExecutor != null) {
            netExecutor.shutdownNow();
        }
        if (bgExecutor != null) {
            bgExecutor.execute(() -> background.delete(true));
            bgExecutor.shutdown();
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

    private boolean dualConfigured() {
        return libraryStore!=null && libraryStore.vault!=null && libraryStore.vault.enabled(deviceId);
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

    private void applyReaderDirection(ReaderSettings settings) {
        int orientation;
        switch (settings.screenDirection) {
            case "portrait": orientation = ActivityInfo.SCREEN_ORIENTATION_PORTRAIT; break;
            case "left": orientation = ActivityInfo.SCREEN_ORIENTATION_LANDSCAPE; break;
            case "right": orientation = ActivityInfo.SCREEN_ORIENTATION_REVERSE_LANDSCAPE; break;
            default: orientation = ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED;
        }
        if (getRequestedOrientation() != orientation) setRequestedOrientation(orientation);
    }

    private void pushSafeAreaInsetsToWeb() {
        if (webView != null && webPageReady) {
            final int topDp = toDp(insetTopPx);
            final int botDp = toDp(insetBottomPx);
            webView.evaluateJavascript(
                    "window.onBoxReaderInsets && window.onBoxReaderInsets(" + topDp + "," + botDp + ","
                            + toDp(insetLeftPx) + "," + toDp(insetRightPx) + ");",
                    null
            );
        }
    }

    private boolean isSystemDark() {
        return (getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK)
                == Configuration.UI_MODE_NIGHT_YES;
    }

    private String resolveEffectiveTheme(ReaderSettings settings) {
        if (settings == null) return "light";
        if (settings.followSystemDark && isSystemDark() && !PageCurlOverlayView.isNight(settings.theme)) return "dark";
        return settings.theme;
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
            String effTheme = resolveEffectiveTheme(settings);
            boolean dark = PageCurlOverlayView.isNight(effTheme);
            int bg = PageCurlOverlayView.pageColor(effTheme);
            if (curlOverlay != null) {
                curlOverlay.setTurnSpeed(settings.turnSpeed);
                if (!"curl".equals(settings.pageMode)) curlOverlay.releaseBitmapsIfIdle();
            }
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

    private void cancelOfflineProbe() {
        uiHandler.removeCallbacks(offlineProbeRunnable);
    }

    private void scheduleOfflineProbe(long delayMs) {
        cancelOfflineProbe();
        if (!isForeground || launchedOnline || isFinishing() || isDestroyed()) return;
        if ((deviceIp == null || deviceIp.trim().isEmpty()) && (deviceId == null || deviceId.trim().isEmpty())) return;
        uiHandler.postDelayed(offlineProbeRunnable, delayMs);
    }

    private void runOfflineProbe() {
        if (!isForeground || launchedOnline || isFinishing() || isDestroyed()) return;
        if (bgExecutor == null || bgExecutor.isShutdown()) return;
        if (!offlineProbeInFlight.compareAndSet(false, true)) return;
        final String curIp = deviceIp != null ? deviceIp.trim() : "";
        final int curPort = devicePort > 0 ? devicePort : 9527;
        final String targetId = deviceId != null ? deviceId.trim() : "";
        try {
            bgExecutor.submit(() -> {
                boolean reachable = false;
                String newIp = curIp;
                int newPort = curPort;
                try {
                    if (!curIp.isEmpty()) {
                        reachable = KindleBoxApi.isDeviceReachable(curIp, curPort, targetId, 1200);
                    }
                    if (!reachable && !targetId.isEmpty()) {
                        DiscoveredDevice found = LanDiscoveryEngine.findDeviceByUdp(getApplicationContext(), targetId, 650);
                        if (found != null && found.ip != null && !found.ip.trim().isEmpty()) {
                            reachable = true;
                            newIp = found.ip.trim();
                            newPort = found.port > 0 ? found.port : curPort;
                            if (deviceStore != null) {
                                try {
                                    deviceStore.upsertDiscovered(found, false);
                                } catch (Throwable ignored) {
                                }
                            }
                        }
                    }
                } catch (Throwable ignored) {
                } finally {
                    final boolean finalReachable = reachable;
                    final String finalIp = newIp;
                    final int finalPort = newPort;
                    offlineProbeInFlight.set(false);
                    uiHandler.post(() -> {
                        if (isFinishing() || isDestroyed()) return;
                        if (finalReachable) {
                            deviceIp = finalIp;
                            devicePort = finalPort;
                            launchedOnline = true;
                            cancelOfflineProbe();
                            if (webView != null && webPageReady) {
                                webView.evaluateJavascript("window.onBoxReaderOnlineChanged && window.onBoxReaderOnlineChanged(true);", null);
                            }
                            lastAutoSyncMs = SystemClock.uptimeMillis();
                            dispatchSync(null, true);
                        } else {
                            scheduleOfflineProbe(OFFLINE_PROBE_INTERVAL_MS);
                        }
                    });
                }
            });
        } catch (Throwable ignored) {
            offlineProbeInFlight.set(false);
            scheduleOfflineProbe(OFFLINE_PROBE_INTERVAL_MS);
        }
    }

    private void applySystemUi(boolean showBars) {
        hudVisible = false;
        try {
            View decor = getWindow() != null ? getWindow().getDecorView() : null;
            if (decor != null && Build.VERSION.SDK_INT >= 30) {
                WindowInsetsController ctrl = decor.getWindowInsetsController();
                if (ctrl != null) {
                    ctrl.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                    ctrl.hide(WindowInsets.Type.statusBars());
                }
            }
        } catch (Throwable ignored) {
        }
    }

    private String resolvePhoneDeviceName() {
        String globalName = "";
        try {
            String raw = Settings.Global.getString(getContentResolver(), Settings.Global.DEVICE_NAME);
            if (raw != null && !raw.trim().isEmpty()) {
                globalName = raw;
            } else {
                String bt = Settings.Secure.getString(getContentResolver(), "bluetooth_name");
                if (bt != null) {
                    globalName = bt;
                }
            }
        } catch (Throwable ignored) {
        }
        return DeviceModels.formatPhoneClientName(globalName, Build.BRAND, Build.MODEL);
    }

    private static String strExtra(Intent it, String key) {
        if (it == null) return "";
        String v = it.getStringExtra(key);
        return v != null ? v.trim() : "";
    }

    private JSONObject buildSyncResultJson(SyncResult r, boolean silent) {
        JSONObject out = new JSONObject();
        try {
            out.put("ok", r.ok);
            out.put("silent", silent);
            out.put("legadoRunning", r.legadoRunning);
            out.put("needsAuth", r.needsAuth);
            out.put("unreachable", r.unreachable);
            out.put("message", r.message);
            out.put("readingTimeDeltaSec", r.readingTimeDeltaSec);
            if (r.dual) {
                out.put("dual", true).put("partial", r.partial)
                        .put("online", r.lanConnected || r.lanPending)
                        .put("lanPending", r.lanPending).put("davComplete", r.davComplete);
                if (r.dualConflict!=null) out.put("dualConflict",r.dualConflict);
            } else if (r.ok) {
                launchedOnline = true;
                out.put("online", true);
                uiHandler.post(this::cancelOfflineProbe);
            } else if (r.unreachable) {
                launchedOnline = false;
                out.put("online", false);
                uiHandler.post(() -> scheduleOfflineProbe(OFFLINE_PROBE_INTERVAL_MS));
            }
            if (r.conflict != null) {
                SyncConflict c = r.conflict;
                JSONObject co = new JSONObject();
                co.put("bookName", c.bookName);
                co.put("localChapterTitle", c.localChapterTitle);
                co.put("remoteChapterTitle", c.remoteChapterTitle);
                co.put("localPct", c.localPct);
                co.put("remotePct", c.remotePct);
                co.put("localChapterPct", c.localChapterPct);
                co.put("remoteChapterPct", c.remoteChapterPct);
                co.put("localProgress", c.localProgress.toJson());
                co.put("remoteProgress", c.remoteProgress.toJson());
                out.put("conflict", co);
            }
            if (indexChanged()) {
                // Never hand a conflict or new coordinates to a page with the old TOC.
                txtSyncResult = out;
                return new JSONObject().put("reloadTxt", true);
            }
            if (r.ok) {
                CachedBookMeta fresh = libraryStore.getBookMeta(deviceId, bookId);
                if (fresh != null) {
                    bookMeta = fresh;
                    out.put("progress", fresh.localProgress.toJson());
                    out.put("remoteProgress", fresh.remoteProgress.toJson());
                    out.put("hasUnsynced", r.pending || fresh.progressDirty || fresh.annotationsDirty
                            || libraryStore.hasDirtyReadingTime(deviceId, bookId));
                    long[] rtInfo = resolveBookReadingTimeDisplay(fresh);
                    out.put("bookReadingSec", rtInfo[0]);
                    out.put("readingSecIsTotal", rtInfo[1] == 1L);
                    out.put("phoneReadingSec", rtInfo[2]);
                }
                JSONArray annArr = new JSONArray();
                for (ReaderAnnotation a : libraryStore.getAnnotations(deviceId, bookId)) {
                    if (!a.deleted) annArr.put(a.toJson());
                }
                out.put("annotations", annArr);
            }
        } catch (Exception ignored) {
        }
        return out;
    }

    private void dispatchSync(final String resolution, final boolean silent) {
        if (bgExecutor == null || bgExecutor.isShutdown()) return;
        try {
            bgExecutor.submit(() -> {
                String resArg = (resolution != null && !resolution.trim().isEmpty()) ? resolution.trim() : null;
                if (silent) runOnUiThread(() -> {
                    if (webView != null && !isFinishing() && !isDestroyed())
                        webView.evaluateJavascript("window.onBoxReaderSyncStart?.()", null);
                });
                SyncResult r = syncManager.syncReader(deviceId, !launchedOnline && dualConfigured()?null:buildOnlineDevice(),clientToken,bookId,resArg,false);
                if (!r.ok || (r.dual && !r.davComplete)) {
                    Log.w("LBReader", "sync failed silent=" + silent
                            + " unreachable=" + r.unreachable
                            + " needsAuth=" + r.needsAuth
                            + " legadoRunning=" + r.legadoRunning
                            + " conflict=" + (r.conflict != null)
                            + " msg=" + r.message);
                }
                JSONObject out = buildSyncResultJson(r, silent);
                final String js = "window.onBoxReaderSyncResult && window.onBoxReaderSyncResult(" + out.toString() + ");";
                runOnUiThread(() -> {
                    if (webView != null && !isFinishing() && !isDestroyed()) webView.evaluateJavascript(js, null);
                });
            });
        } catch (Throwable ignored) {
        }
    }

    private long[] resolveBookReadingTimeDisplay(CachedBookMeta meta) {
        long localSum = 0L;
        Map<String, Long> rt = libraryStore.getBookReadingTime(deviceId, bookId);
        for (Long v : rt.values()) {
            if (v != null && v > 0) localSum += v;
        }
        long pendingSec = libraryStore.getPendingReadingSeconds(deviceId, bookId);
        if (meta != null && meta.remoteReadingSec > 0L) {
            return new long[]{ Math.max(meta.remoteReadingSec + pendingSec, localSum), 1L, localSum };
        }
        return new long[]{ localSum, 0L, localSum };
    }

    private boolean indexChanged() {
        if (!"txt".equalsIgnoreCase(bookMeta.format) || txtRevision == libraryStore.txtRevision) return false;
        synchronized (libraryStore) {
            CachedBookMeta current = libraryStore.getBookMeta(deviceId, bookId);
            if (current == null || !TxtIndexRecovery.same(bookMeta.chapters, current.chapters)) return true;
            txtRevision = libraryStore.txtRevision;
            return false;
        }
    }

    private final class ReaderBridge {
        // The old WebView can flush a pending timer after the index was installed.
        private void checkIndex() throws IOException {
            if (indexChanged()) throw new IOException("TXT 目录已更新，请重新打开本书");
        }

        @JavascriptInterface
        public String getInitData() {
            try {
                synchronized (libraryStore) {
                    CachedBookMeta fresh = libraryStore.getBookMeta(deviceId, bookId);
                    if (fresh != null) bookMeta = fresh;
                    txtRevision = libraryStore.txtRevision;
                }
                JSONObject res = new JSONObject();
                res.put("txtSyncResult", txtSyncResult);
                txtSyncResult = null;
                res.put("ok", true);
                res.put("bookId", bookMeta.bookId);
                res.put("name", bookMeta.name);
                res.put("author", bookMeta.author);
                res.put("format", bookMeta.format);
                // This bridge runs off the UI thread, including after process recreation.
                if (!dualConfigured() && libraryStore.vault!=null) {
                    try { libraryStore.vault.syncConfig(deviceId); } catch (Exception ignored) {}
                }
                res.put("dual", dualConfigured());
                res.put("online", launchedOnline && buildOnlineDevice() != null);
                libraryStore.touchBookOpened(deviceId, bookId);

                List<ChapterEntry> chapters = LocalBookEngine.readingChapters(bookFile, bookMeta.format, bookMeta.chapters);
                boolean txtParts = bookMeta.chapters.isEmpty() && !chapters.isEmpty();
                res.put("txtParts", txtParts);
                if (txtParts) res.put("txtToc", TxtReader.partToc(bookFile));
                long[] weights = LocalBookEngine.computeChapterWeights(bookFile, bookMeta.format, chapters);
                JSONArray chArr = new JSONArray();
                for (int i = 0; i < chapters.size(); i++) {
                    JSONObject chObj = chapters.get(i).toJson();
                    if (i < weights.length && weights[i] > 0 && chObj.optLong("length", 0) <= 0) {
                        chObj.put("length", weights[i]);
                    }
                    chArr.put(chObj);
                }
                res.put("chapters", chArr);

                res.put("progress", (bookMeta.localProgress != null ? bookMeta.localProgress : bookMeta.baseProgress).toJson());
                res.put("remoteProgress", (bookMeta.remoteProgress != null ? bookMeta.remoteProgress : bookMeta.baseProgress).toJson());
                res.put("hasUnsynced", bookMeta.progressDirty || bookMeta.annotationsDirty
                        || libraryStore.getPendingReadingSeconds(deviceId, bookId) > 0L);

                JSONArray annArr = new JSONArray();
                for (ReaderAnnotation a : libraryStore.getAnnotations(deviceId, bookId)) {
                    if (!a.deleted) annArr.put(a.toJson());
                }
                res.put("annotations", annArr);
                res.put("settings", currentSettings.toJson());
                res.put("hasBackgroundPhoto", background.available());
                res.put("deviceId", deviceId);
                res.put("systemDark", isSystemDark());

                JSONArray fontArr = new JSONArray();
                for (CachedFont f : libraryStore.listCachedFonts()) fontArr.put(f.toJson());
                res.put("fonts", fontArr);

                long[] rtInfo = resolveBookReadingTimeDisplay(bookMeta);
                res.put("bookReadingSec", rtInfo[0]);
                res.put("readingSecIsTotal", rtInfo[1] == 1L);
                res.put("phoneReadingSec", rtInfo[2]);
                res.put("safeTopDp", toDp(insetTopPx));
                res.put("safeBottomDp", toDp(insetBottomPx));
                res.put("safeLeftDp", toDp(insetLeftPx));
                res.put("safeRightDp", toDp(insetRightPx));
                res.put("brightness", getBrightness());
                res.put("deviceStatus", readDeviceStatusJson());
                AiConfig aiCfg = libraryStore.getAiConfig();
                res.put("aiConfigured", aiCfg.isConfigured());
                res.put("aiProvider", aiCfg.provider);
                res.put("aiModel", aiCfg.model);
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
        public String positionBeforeSync() {
            try {
                CachedBookMeta current = libraryStore.getBookMeta(deviceId, bookId);
                if (current == null || current.cachedAt != bookMeta.cachedAt) return "";
                ReadingProgress prior = libraryStore.beforeSync(deviceId, current);
                return prior == null ? "" : prior.toJson().toString();
            } catch (Exception unavailable) {
                return "";
            }
        }

        @JavascriptInterface
        public boolean saveProgress(String chapter, int chapterIndex, long offset, String context, boolean finished) {
            return savePosition(chapter, chapterIndex, offset, context, finished, false);
        }

        @JavascriptInterface
        public boolean savePosition(String chapter, int chapterIndex, long offset, String context, boolean finished, boolean localOnly) {
            try {
                long now = System.currentTimeMillis() / 1000L;
                ReadingProgress p = new ReadingProgress(chapter, chapterIndex, offset, context, finished, now, localOnly);
                synchronized (libraryStore) {
                    checkIndex();
                    libraryStore.saveLocalProgress(deviceId, bookId, p);
                }
                return true;
            } catch (RuntimeException | IOException e) {
                return false;
            }
        }

        @JavascriptInterface
        public String bookmarkText(String html, boolean epub) {
            return ReaderAnchors.paragraphs(html, epub);
        }

        @JavascriptInterface
        public String updateBookmarks(String changes) {
            try {
                synchronized (libraryStore) {
                    checkIndex();
                    return toActiveAnnJsonArray(libraryStore.updateBookmarks(deviceId, bookId, new JSONArray(changes)));
                }
            } catch (Exception ignored) {
                return "null";
            }
        }

        @JavascriptInterface
        public String saveAnnotation(String id, String kind, String chapter, String quote, String note, long start, long end) {
            try {
                long now = System.currentTimeMillis() / 1000L;
                String cleanId = (id != null && !id.trim().isEmpty()) ? id.trim() : ("m_" + System.currentTimeMillis());
                ReaderAnnotation ann = new ReaderAnnotation(cleanId, kind, chapter, quote, note, start, end, now, false);
                synchronized (libraryStore) {
                    checkIndex();
                    return toActiveAnnJsonArray(libraryStore.upsertAnnotation(deviceId, bookId, ann));
                }
            } catch (Throwable ignored) {
                return "null";
            }
        }

        @JavascriptInterface
        public String deleteAnnotation(String id) {
            try {
                synchronized (libraryStore) {
                    checkIndex();
                    return toActiveAnnJsonArray(libraryStore.deleteAnnotation(deviceId, bookId, id));
                }
            } catch (Throwable ignored) {
                return "null";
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
        public void chooseBackgroundPhoto() {
            runOnUiThread(ReaderActivity.this::pickBackground);
        }

        @JavascriptInterface
        public boolean finishBackgroundPhoto(boolean apply) {
            return apply ? background.commit() : background.delete(true);
        }

        @JavascriptInterface
        public boolean removeBackgroundPhoto() {
            return background.delete(false);
        }

        @JavascriptInterface
        public void saveSettings(final String json) {
            try {
                ReaderSettings next = ReaderSettings.fromJson(new JSONObject(json));
                ReaderSettings old = currentSettings;
                currentSettings = next;
                libraryStore.saveSettings(next, ForkJoinPool.commonPool());
                if (old != null && old.theme.equals(next.theme) && old.pageMode.equals(next.pageMode)
                        && old.screenDirection.equals(next.screenDirection) && old.turnSpeed.equals(next.turnSpeed)
                        && old.followSystemDark == next.followSystemDark && old.keepScreenOn == next.keepScreenOn) return;
                runOnUiThread(() -> {
                    if (!isFinishing() && !isDestroyed()) {
                        applyReaderDirection(next);
                        applyThemeFlags(next);
                    }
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
            dispatchSync(resolution, false);
        }

        @JavascriptInterface
        public void syncOnOpen() {
            if (!dualConfigured() && (!launchedOnline || buildOnlineDevice() == null)) return;
            lastAutoSyncMs = SystemClock.uptimeMillis();
            dispatchSync(null, true);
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
        public void setEditableFocused(final boolean focused) {
            ReaderWebView v = webView;
            if (v != null) {
                v.setEditableInputFocused(focused);
            }
        }

        @JavascriptInterface
        public boolean isTouchDown() {
            ReaderWebView v = webView;
            return v != null && v.isTouchDown();
        }

        @JavascriptInterface
        public void setSelectionActive(final boolean active) {
            ReaderWebView v = webView;
            if (v != null) {
                v.setSelectionActive(active);
            }
        }

        @JavascriptInterface
        public void beginNativeCurl(
                final int seq, final int dir,
                final float startXRatio, final float startYRatio,
                final float curXRatio, final float curYRatio,
                final boolean interactive, final String theme,
                final float contentTopRatio, final float contentBottomRatio,
                final String fromKey, final String toKey, final String paperKey) {
            runOnUiThread(() -> {
                if (curlOverlay != null && webView != null && !isFinishing() && !isDestroyed()) {
                    if (interactive && webView.touchCancelled) {
                        webView.evaluateJavascript("window.__rbOnCurlFinish(" + seq + ",false)", null);
                        return;
                    }
                    boolean needPaper = curlOverlay.preparePaper(paperKey, webView);
                    curlOverlay.beginCurl(
                            seq, dir, webView,
                            startXRatio, startYRatio, curXRatio, curYRatio,
                            interactive, theme,
                            webView.isTouchDown(), webView.getLastTouchX(), webView.getLastTouchY(), webView.getLastVelocityX(),
                            contentTopRatio, contentBottomRatio, fromKey, toKey);
                    notifyCurlCaptured(seq, needPaper);
                }
            });
        }

        private void notifyCurlCaptured(int seq, boolean needPaper) {
            if (webView != null) webView.evaluateJavascript(
                    "window.__rbOnCurlCurCaptured && window.__rbOnCurlCurCaptured(" + seq + "," + needPaper + ");", null);
        }

        @JavascriptInterface
        public void onNativeCurlPaperReady(int seq) {
            runOnUiThread(() -> {
                if (curlOverlay != null && webView != null && !isDestroyed() && !isFinishing()) {
                    curlOverlay.awaitPaperDraw(seq, webView, () -> notifyCurlCaptured(seq, false));
                }
            });
        }

        @JavascriptInterface
        public void speedUpNativeCurl(final int seq) {
            runOnUiThread(() -> {
                if (curlOverlay != null) curlOverlay.speedUp(seq);
            });
        }

        @JavascriptInterface
        public void onNativeCurlTargetReady(final int seq) {
            waitForCurlPage(seq, false);
        }

        @JavascriptInterface
        public void hideNativeCurl(final int seq) {
            waitForCurlPage(seq, true);
        }

        private void waitForCurlPage(int seq, boolean restoring) {
            runOnUiThread(() -> {
                if (curlOverlay != null && webView != null && !isFinishing() && !isDestroyed()) {
                    curlOverlay.awaitPageDraw(seq, webView, restoring);
                }
            });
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
        public synchronized void searchBook(final String query) {
            if (netExecutor == null || netExecutor.isShutdown()) return;
            if (activeSearch != null) activeSearch.cancel(true);
            final String q = query != null ? query.trim() : "";
            if (q.isEmpty()) return;
            try {
                activeSearch = netExecutor.submit(() -> {
                    JSONArray arr = new JSONArray();
                    if (!q.isEmpty()) {
                        List<LocalBookEngine.SearchMatch> hits = LocalBookEngine.searchBook(bookMeta, bookFile, q, 60);
                        for (LocalBookEngine.SearchMatch m : hits) {
                            try {
                                JSONObject o = new JSONObject();
                                o.put("chapterIndex", m.chapterIndex);
                                o.put("chapterTitle", m.chapterTitle);
                                o.put("offset", m.offset);
                                o.put("snippet", m.snippet);
                                o.put("query", m.query);
                                arr.put(o);
                            } catch (Exception ignored) {
                            }
                        }
                    }
                    if (Thread.currentThread().isInterrupted()) return;
                    final String js = "window.onBoxReaderSearchResults && window.onBoxReaderSearchResults("
                            + JSONObject.quote(q) + "," + arr.toString() + ");";
                    runOnUiThread(() -> {
                        if (webView != null && !isFinishing() && !isDestroyed()) {
                            webView.evaluateJavascript(js, null);
                        }
                    });
                });
            } catch (Throwable ignored) {
            }
        }

        @JavascriptInterface
        public String segmentBionicBatch(final String joinedTexts) {
            long t0 = SystemClock.uptimeMillis();
            String out = ReaderBionicHelper.segmentBatch(joinedTexts);
            long ms = SystemClock.uptimeMillis() - t0;
            Log.i("LBReader", "bionic segmentBatch len=" + (joinedTexts != null ? joinedTexts.length() : 0)
                    + " ms=" + ms + " sample=" + ReaderBionicHelper.extractSample(joinedTexts, out, 10));
            return out;
        }

        @JavascriptInterface
        public void lookupWord(final int reqId, final String word) {
            if (netExecutor == null || netExecutor.isShutdown()) return;
            final String q = word != null ? word : "";
            try {
                netExecutor.submit(() -> {
                    JSONObject result = ReaderLookupClient.lookup(q);
                    final String js = "window.onBoxReaderLookupResult && window.onBoxReaderLookupResult("
                            + reqId + "," + result.toString() + ");";
                    runOnUiThread(() -> {
                        if (webView != null && !isFinishing() && !isDestroyed()) {
                            webView.evaluateJavascript(js, null);
                        }
                    });
                });
            } catch (Throwable ignored) {
            }
        }

        @JavascriptInterface
        public String getAiConfig() {
            try {
                return libraryStore.getAiConfig().toJson().toString();
            } catch (Throwable ignored) {
                return "{}";
            }
        }

        @JavascriptInterface
        public boolean saveAiConfig(final String json) {
            try {
                if (json == null || json.trim().isEmpty()) return false;
                JSONObject obj = new JSONObject(json);
                AiConfig cfg = new AiConfig(
                        obj.optString("provider", "custom"),
                        obj.optString("baseUrl", ""),
                        obj.optString("apiKey", ""),
                        obj.optString("model", "")
                );
                libraryStore.saveAiConfig(cfg);
                return cfg.isConfigured();
            } catch (Throwable ignored) {
                return false;
            }
        }

        @JavascriptInterface
        public void cancelAi() {
            ReaderAiClient.ActiveStream cur = activeAiStream;
            activeAiStream = null;
            if (cur != null) cur.cancel();
        }

        @JavascriptInterface
        public void askAi(final int reqId, final String messagesJson) {
            cancelAi();
            if (netExecutor == null || netExecutor.isShutdown()) return;
            final AiConfig cfg = libraryStore.getAiConfig();
            final JSONArray messages;
            try {
                messages = new JSONArray(messagesJson != null ? messagesJson : "[]");
            } catch (Throwable e) {
                final String errJs = "window.onBoxReaderAiError && window.onBoxReaderAiError("
                        + reqId + "," + JSONObject.quote("提问参数无效") + ");";
                runOnUiThread(() -> {
                    if (webView != null && !isFinishing() && !isDestroyed()) {
                        webView.evaluateJavascript(errJs, null);
                    }
                });
                return;
            }
            final ReaderAiClient.ActiveStream handle = new ReaderAiClient.ActiveStream();
            activeAiStream = handle;
            try {
                netExecutor.submit(() -> ReaderAiClient.streamChat(cfg, messages, handle, new ReaderAiClient.StreamCallback() {
                    @Override
                    public void onDelta(String chunk) {
                        if (handle.cancelled.get() || activeAiStream != handle) return;
                        final String js = "window.onBoxReaderAiDelta && window.onBoxReaderAiDelta("
                                + reqId + "," + JSONObject.quote(chunk) + ");";
                        runOnUiThread(() -> {
                            if (webView != null && !isFinishing() && !isDestroyed() && activeAiStream == handle) {
                                webView.evaluateJavascript(js, null);
                            }
                        });
                    }

                    @Override
                    public void onDone() {
                        if (activeAiStream == handle) activeAiStream = null;
                        final String js = "window.onBoxReaderAiDone && window.onBoxReaderAiDone(" + reqId + ");";
                        runOnUiThread(() -> {
                            if (webView != null && !isFinishing() && !isDestroyed()) {
                                webView.evaluateJavascript(js, null);
                            }
                        });
                    }

                    @Override
                    public void onError(String message) {
                        if (activeAiStream == handle) activeAiStream = null;
                        final String js = "window.onBoxReaderAiError && window.onBoxReaderAiError("
                                + reqId + "," + JSONObject.quote(message != null ? message : "请求失败") + ");";
                        runOnUiThread(() -> {
                            if (webView != null && !isFinishing() && !isDestroyed()) {
                                webView.evaluateJavascript(js, null);
                            }
                        });
                    }
                }));
            } catch (Throwable ignored) {
            }
        }

        @JavascriptInterface
        public void closeReader() {
            closeReaderWithOptions(false);
        }

        @JavascriptInterface
        public void closeReaderWithOptions(final boolean skipSync) {
            skipExitSync = skipSync;
            closingFromReader = true;
            runOnUiThread(() -> {
                if (!isFinishing() && !isDestroyed()) {
                    Intent res = new Intent();
                    res.putExtra(EXTRA_RESULT_BOOK_ID, bookId != null ? bookId : "");
                    res.putExtra(EXTRA_SKIP_EXIT_SYNC, skipSync);
                    setResult(RESULT_OK, res);
                    finish();
                }
            });
        }
    }

    private JSONObject readDeviceStatusJson() {
        JSONObject obj = new JSONObject();
        int batteryPct = -1;
        boolean charging = false;
        boolean powerSave = false;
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
            PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
            powerSave = pm != null && pm.isPowerSaveMode();
        } catch (Throwable ignored) {
        }
        try {
            obj.put("batteryPct", batteryPct);
            obj.put("charging", charging);
            obj.put("powerSave", powerSave);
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

    public static boolean isEditableActionItem(int itemId, char alphaShortcut, CharSequence title,
                                               String pasteLabel, String cutLabel, String pastePlainLabel) {
        if (itemId == android.R.id.paste
                || itemId == android.R.id.cut
                || itemId == android.R.id.pasteAsPlainText
                || (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && itemId == android.R.id.autofill)) {
            return true;
        }
        char lower = Character.toLowerCase(alphaShortcut);
        if (lower == 'v' || lower == 'x') {
            return true;
        }
        if (title != null) {
            String t = title.toString().trim();
            if (!t.isEmpty()) {
                if (pasteLabel != null && !pasteLabel.isEmpty() && t.equalsIgnoreCase(pasteLabel)) return true;
                if (cutLabel != null && !cutLabel.isEmpty() && t.equalsIgnoreCase(cutLabel)) return true;
                if (pastePlainLabel != null && !pastePlainLabel.isEmpty() && t.equalsIgnoreCase(pastePlainLabel)) return true;
            }
        }
        return false;
    }

    private static final class ReaderWebView extends WebView {
        private volatile boolean editableInputFocused = false;
        private volatile boolean touchDown = false;
        private boolean touchCancelled;
        private volatile boolean selectionActive = false;
        private volatile float lastTouchX = Float.NaN;
        private volatile float lastTouchY = Float.NaN;
        private volatile float lastVelocityX = 0f;
        private boolean cancelledWebViewForCurl = false;
        private VelocityTracker touchVelTracker;
        private volatile PageCurlOverlayView curlOverlay;

        ReaderWebView(Context context) {
            super(context);
        }

        @Override protected void onDraw(Canvas canvas) {
            super.onDraw(canvas);
            // A software snapshot of a hardware WebView is not a window frame.
            if (curlOverlay != null && (canvas.isHardwareAccelerated() || !isHardwareAccelerated())) {
                curlOverlay.onPageDrawn();
            }
        }

        void setCurlOverlay(PageCurlOverlayView overlay) {
            this.curlOverlay = overlay;
        }

        void setEditableInputFocused(boolean focused) {
            this.editableInputFocused = focused;
        }

        boolean isTouchDown() {
            return touchDown;
        }

        float getLastTouchX() {
            return lastTouchX;
        }

        float getLastTouchY() {
            return lastTouchY;
        }

        float getLastVelocityX() {
            return lastVelocityX;
        }

        void setSelectionActive(boolean active) {
            this.selectionActive = active;
        }

        @Override
        protected void onDetachedFromWindow() {
            if (touchVelTracker != null) {
                touchVelTracker.recycle();
                touchVelTracker = null;
            }
            super.onDetachedFromWindow();
        }

        @Override
        public boolean dispatchTouchEvent(MotionEvent ev) {
            if (ev != null) {
                int action = ev.getActionMasked();
                if (action == MotionEvent.ACTION_CANCEL) touchCancelled = true;
                if (action == MotionEvent.ACTION_DOWN) touchCancelled = false;
                lastTouchX = ev.getX();
                lastTouchY = ev.getY();
                if (action == MotionEvent.ACTION_DOWN) {
                    cancelledWebViewForCurl = false;
                    lastVelocityX = 0f;
                    if (touchVelTracker == null) {
                        touchVelTracker = VelocityTracker.obtain();
                    } else {
                        touchVelTracker.clear();
                    }
                    touchVelTracker.addMovement(ev);
                } else if (touchVelTracker != null) {
                    touchVelTracker.addMovement(ev);
                    if (action == MotionEvent.ACTION_MOVE || action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) {
                        touchVelTracker.computeCurrentVelocity(1000);
                        lastVelocityX = touchVelTracker.getXVelocity();
                    }
                }
            }

            PageCurlOverlayView curl = this.curlOverlay;
            if (ev != null && curl != null) {
                int action = ev.getActionMasked();
                if (curl.isInteractiveDragActive()) {
                    if (!cancelledWebViewForCurl) {
                        cancelledWebViewForCurl = true;
                        MotionEvent cancelEv = MotionEvent.obtain(ev);
                        cancelEv.setAction(MotionEvent.ACTION_CANCEL);
                        try {
                            super.dispatchTouchEvent(cancelEv);
                        } finally {
                            cancelEv.recycle();
                        }
                    }
                    if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) {
                        touchDown = false;
                        cancelledWebViewForCurl = false;
                    }
                    curl.onExternalTouchEvent(ev, lastVelocityX);
                    return true;
                }
                if (curl.isHoldOriginal()) {
                    if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) {
                        touchDown = false;
                        cancelledWebViewForCurl = false;
                    }
                    return true;
                }
            }
            if (ev != null) {
                int action = ev.getActionMasked();
                if (action == MotionEvent.ACTION_DOWN || action == MotionEvent.ACTION_POINTER_DOWN) {
                    touchDown = true;
                } else if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) {
                    boolean wasDown = touchDown;
                    touchDown = false;
                    cancelledWebViewForCurl = false;
                    if (wasDown && selectionActive) {
                        post(() -> {
                            try {
                                evaluateJavascript("window.__rbOnTouchEnd && window.__rbOnTouchEnd();", null);
                            } catch (Throwable ignored) {
                            }
                        });
                    }
                }
            }
            return super.dispatchTouchEvent(ev);
        }

        @Override
        public void onWindowFocusChanged(boolean hasWindowFocus) {
            super.onWindowFocusChanged(hasWindowFocus);
            if (!hasWindowFocus) {
                touchDown = false;
            }
        }

        @Override
        public ActionMode startActionMode(ActionMode.Callback callback) {
            if (editableInputFocused) {
                return super.startActionMode(callback);
            }
            return super.startActionMode(wrapConditionalActionMode(callback));
        }

        @Override
        public ActionMode startActionMode(ActionMode.Callback callback, int type) {
            if (editableInputFocused) {
                return super.startActionMode(callback, type);
            }
            return super.startActionMode(wrapConditionalActionMode(callback), type);
        }

        private ActionMode.Callback wrapConditionalActionMode(final ActionMode.Callback orig) {
            return new ActionMode.Callback2() {
                private boolean allowNative = false;

                @Override
                public boolean onCreateActionMode(ActionMode mode, Menu menu) {
                    boolean created = orig == null || orig.onCreateActionMode(mode, menu);
                    allowNative = editableInputFocused || hasEditableMenuAction(getContext(), menu);
                    if (allowNative) {
                        return created;
                    }
                    if (menu != null) menu.clear();
                    return true;
                }

                @Override
                public boolean onPrepareActionMode(ActionMode mode, Menu menu) {
                    if (!allowNative && (editableInputFocused || hasEditableMenuAction(getContext(), menu))) {
                        allowNative = true;
                    }
                    if (allowNative) {
                        return orig != null && orig.onPrepareActionMode(mode, menu);
                    }
                    if (menu != null) menu.clear();
                    return false;
                }

                @Override
                public boolean onActionItemClicked(ActionMode mode, MenuItem item) {
                    if (allowNative && orig != null) {
                        return orig.onActionItemClicked(mode, item);
                    }
                    return false;
                }

                @Override
                public void onDestroyActionMode(ActionMode mode) {
                    if (orig != null) orig.onDestroyActionMode(mode);
                }

                @Override
                public void onGetContentRect(ActionMode mode, View view, Rect outRect) {
                    if (allowNative) {
                        if (orig instanceof ActionMode.Callback2) {
                            ((ActionMode.Callback2) orig).onGetContentRect(mode, view, outRect);
                        } else {
                            super.onGetContentRect(mode, view, outRect);
                        }
                        return;
                    }
                    if (outRect != null) outRect.set(0, 0, 0, 0);
                }
            };
        }

        private static boolean hasEditableMenuAction(Context context, Menu menu) {
            if (menu == null) return false;
            String pasteLabel = "";
            String cutLabel = "";
            String pastePlainLabel = "";
            if (context != null) {
                try { pasteLabel = context.getString(android.R.string.paste); } catch (Throwable ignored) {}
                try { cutLabel = context.getString(android.R.string.cut); } catch (Throwable ignored) {}
                try {
                    int id = context.getResources().getIdentifier("paste_as_plain_text", "string", "android");
                    if (id != 0) pastePlainLabel = context.getString(id);
                } catch (Throwable ignored) {}
            }
            for (int i = 0; i < menu.size(); i++) {
                MenuItem item = menu.getItem(i);
                if (item == null) continue;
                if (isEditableActionItem(item.getItemId(), item.getAlphabeticShortcut(), item.getTitle(),
                        pasteLabel, cutLabel, pastePlainLabel)) {
                    return true;
                }
            }
            return false;
        }
    }
}
