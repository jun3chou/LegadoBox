package cn.legadobox.companion;

import android.Manifest;
import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;
import android.animation.ObjectAnimator;
import android.app.Activity;
import android.app.AlertDialog;
import android.app.Dialog;
import android.app.DownloadManager;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.ContentValues;
import android.content.Context;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.ColorStateList;
import android.content.res.Configuration;
import android.database.Cursor;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.ColorFilter;
import android.graphics.Insets;
import android.graphics.Paint;
import android.graphics.PixelFormat;
import android.graphics.RadialGradient;
import android.graphics.Rect;
import android.graphics.RectF;
import android.graphics.RenderEffect;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.graphics.drawable.ColorDrawable;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.media.MediaScannerConnection;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.os.Handler;
import android.os.Looper;
import android.provider.MediaStore;
import android.provider.OpenableColumns;
import android.provider.Settings;
import android.text.Editable;
import android.text.InputFilter;
import android.text.InputType;
import android.text.TextUtils;
import android.text.TextWatcher;
import android.transition.ChangeBounds;
import android.transition.Fade;
import android.transition.TransitionManager;
import android.transition.TransitionSet;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.animation.AccelerateInterpolator;
import android.view.animation.DecelerateInterpolator;
import android.view.animation.PathInterpolator;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputMethodManager;
import android.webkit.CookieManager;
import android.webkit.DownloadListener;
import android.webkit.JavascriptInterface;
import android.webkit.URLUtil;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.ArrayAdapter;
import android.widget.Button;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.ScrollView;
import android.widget.Spinner;
import android.widget.TextView;
import cn.legadobox.companion.model.DeviceModels;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.model.DeviceModels.HubLightState;
import cn.legadobox.companion.model.DeviceModels.QrPayload;
import cn.legadobox.companion.model.DeviceModels.ShareAction;
import cn.legadobox.companion.model.DeviceModels.SharedFileItem;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.net.KindleBoxApi.ActionResult;
import cn.legadobox.companion.net.KindleBoxApi.AuthCheckResult;
import cn.legadobox.companion.net.KindleBoxApi.BindResult;
import cn.legadobox.companion.net.KindleBoxApi.SelfUpdateCheckResult;
import cn.legadobox.companion.net.KindleBoxApi.UploadResult;
import cn.legadobox.companion.net.KindleBoxApi.WallpaperDescriptor;
import cn.legadobox.companion.install.ApkInstallResultReceiver;
import cn.legadobox.companion.install.AppReleaseHistory;
import cn.legadobox.companion.install.AppSelfUpdateManager;
import cn.legadobox.companion.install.AppSelfUpdateManager.AppUpdateCheckResult;
import cn.legadobox.companion.install.InstallWizardActivity;
import cn.legadobox.companion.ui.OfflineBoxView;
import cn.legadobox.companion.reader.LocalLibraryStore;
import cn.legadobox.companion.reader.ShelfHomeView;
import cn.legadobox.companion.reader.ReaderActivity;
import cn.legadobox.companion.reader.ReaderModels;
import cn.legadobox.companion.reader.ReaderSyncManager;
import cn.legadobox.companion.net.LanDiscoveryEngine;
import cn.legadobox.companion.net.LanDiscoveryEngine.ScanMode;
import cn.legadobox.companion.remote.RemoteModels.RemoteDeviceTarget;
import cn.legadobox.companion.remote.RemotePrefs;
import cn.legadobox.companion.remote.RemoteTurnActivity;
import cn.legadobox.companion.store.DeviceStore;
import cn.legadobox.companion.store.WallpaperPreviewCache;
import cn.legadobox.companion.ui.Kindle3DInspectView;
import cn.legadobox.companion.ui.KindlePortalTransition;
import cn.legadobox.companion.ui.KindleShellPalette;
import cn.legadobox.companion.ui.KindleShellPalette.ShellColor;
import cn.legadobox.companion.ui.KindleShowcaseViews.KindleSilhouetteView;
import cn.legadobox.companion.ui.KindleShowcaseViews.LayoutModeIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.MenuIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.MiniBatteryView;
import cn.legadobox.companion.ui.KindleShowcaseViews.MoreDotsIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.QrIconView;
import cn.legadobox.companion.ui.KindleShowcaseViews.RadarDotView;
import cn.legadobox.companion.ui.KindleShowcaseViews.RadarShowcaseView;
import cn.legadobox.companion.ui.KindleShowcaseViews.RemoteIconView;
import cn.legadobox.companion.ui.PullToRefreshLayout;
import cn.legadobox.companion.ui.KindleShowcaseViews.UpdateIconView;
import cn.legadobox.companion.ui.ReleaseNotesView;
import cn.legadobox.companion.util.ShareImageProvider;
import cn.legadobox.companion.util.WebDownloadHelper;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import org.json.JSONObject;


final class MainWebViewController {
    final MainActivity host;

    MainWebViewController(MainActivity host) {
        this.host = host;
    }

    void prepareWebView(BoundDevice offline) {
        if (host.webView != null) {
            if (offline == null && !(host.webView instanceof OfflineBoxView)) return;
            host.webStage.removeView(host.webView);
            host.webView.destroy();
        }
        if (offline == null) {
            host.webView = new WebView(host);
            configureWebView(host.webView);
        } else {
            final BoundDevice offlineTarget = offline;
            host.offlineBoundDevice = offline;
            LocalLibraryStore library = host.getLibraryStore();
            host.webView = new OfflineBoxView(
                    host, offline, host::showHubView,
                    () -> {
                        host.webPageReady = true;
                        host.notifyWebPageReady();
                    },
                    () -> library.buildOfflineLibraryJson(offlineTarget.deviceId),
                    null, () -> host.reconnectOfflineDevice(offlineTarget),
                    bookId -> library.ensureLocalCoverFile(offlineTarget.deviceId, bookId),
                    null);
        }
        host.webView.setFocusable(true);
        host.webView.setFocusableInTouchMode(true);
        host.webView.setBackgroundColor(host.isDarkTheme ? Color.parseColor("#0B0C0E") : Color.parseColor("#FFFFFF"));
        host.webView.setHorizontalScrollBarEnabled(false);
        host.webStage.addView(host.webView, 0, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
    }

    void configureWebView(WebView wv) {
        WebSettings ws = wv.getSettings();
        ws.setJavaScriptEnabled(true);
        ws.setDomStorageEnabled(true);
        ws.setAllowFileAccess(true);
        ws.setMixedContentMode(WebSettings.MIXED_CONTENT_ALWAYS_ALLOW);
        ws.setUseWideViewPort(true);
        ws.setLoadWithOverviewMode(true);
        String defaultUa = ws.getUserAgentString();
        ws.setUserAgentString(defaultUa + " " + KindleBoxApi.USER_AGENT_TAG);

        CookieManager.getInstance().setAcceptCookie(true);
        CookieManager.getInstance().setAcceptThirdPartyCookies(wv, true);
        wv.addJavascriptInterface(new CompanionBridge(), "LegadoCompanion");

        wv.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onConsoleMessage(android.webkit.ConsoleMessage cm) {
                if (cm != null && cm.message() != null && cm.message().startsWith("[LBConn]")) {
                    android.util.Log.i("LBWeb", cm.message());
                }
                return super.onConsoleMessage(cm);
            }

            @Override
            public boolean onShowFileChooser(
                    WebView view,
                    ValueCallback<Uri[]> filePathCallback,
                    FileChooserParams fileChooserParams
            ) {
                if (host.fileUploadCallback != null) {
                    host.fileUploadCallback.onReceiveValue(null);
                }
                host.fileUploadCallback = filePathCallback;
                Intent intent = new Intent(Intent.ACTION_GET_CONTENT);
                intent.addCategory(Intent.CATEGORY_OPENABLE);
                intent.setType("*/*");
                if (fileChooserParams != null && fileChooserParams.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE) {
                    intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
                }
                try {
                    host.awaitingInternalActivityResult = true;
                    host.startActivityForResult(Intent.createChooser(intent, "选择文件"), host.REQ_FILE_CHOOSER);
                } catch (Exception e) {
                    host.awaitingInternalActivityResult = false;
                    host.fileUploadCallback = null;
                    host.toast("无法打开文件选择器");
                    return false;
                }
                return true;
            }
        });

        wv.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                Uri u = request.getUrl();
                if (u == null) return false;
                String urlHost = u.getHost();
                if (host.activeDevice != null && urlHost != null
                        && (urlHost.equals(host.activeDevice.ip) || (!host.activeDevice.mdnsHost.isEmpty() && urlHost.equalsIgnoreCase(host.activeDevice.mdnsHost)))) {
                    return false;
                }
                try {
                    host.startActivity(new Intent(Intent.ACTION_VIEW, u));
                } catch (Exception ignored) {
                }
                return true;
            }

            @Override
            public void onPageStarted(WebView view, String url, Bitmap favicon) {
                super.onPageStarted(view, url, favicon);
                if (view != host.webView) return;
                // A fragment-only return to #status keeps the same document and bridge.
                host.webBridgeAcked = false;
                host.webPageReady = false;
                host.webInsetsInstalled = false;
            }

            @Override
            public void onPageCommitVisible(WebView view, String url) {
                if (view != host.webView) return;
                super.onPageCommitVisible(view, url);
                host.completeWebRevealIfPending();
                if (host.webView != null && host.webView.getAlpha() < 1f) {
                    host.webView.animate().alpha(1f).setDuration(200L).start();
                }
            }

            @Override
            public void onPageFinished(WebView view, String url) {
                if (view != host.webView) return;
                super.onPageFinished(view, url);
                // WebView may report several finishes for one document.
                if (!host.webPageReady) {
                    host.webPageReady = true;
                    host.notifyWebPageReady();
                }
                if (host.activeDevice != null && url != null && !url.startsWith("about:blank")) {
                    if (!host.activeDeviceOnline) {
                        // Page just (re)loaded successfully: re-probe instead of pushing a stale offline state.
                        startActiveDeviceWatch(true);
                    }
                    host.lastWebPageFinishedAtMs = android.os.SystemClock.uptimeMillis();
                    android.util.Log.i("LBNative", "onPageFinished url=" + url + " nativeOnline=" + host.activeDeviceOnline);
                }
            }

            @Override
            public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
                if (view == host.webView && request != null && request.isForMainFrame()) {
                    host.completeWebRevealIfPending();
                    if (host.webNativeTopBar != null) host.webNativeTopBar.setVisibility(View.VISIBLE);
                    host.webInsetsInstalled = false;
                    host.applyContainerInsets();
                    host.webErrorOverlay.setVisibility(View.VISIBLE);
                }
            }
        });

        wv.setDownloadListener(new DownloadListener() {
            @Override
            public void onDownloadStart(String url, String userAgent, String contentDisposition, String mimeType, long contentLength) {
                try {
                    if (url == null || url.trim().isEmpty()) {
                        host.toastErr("无效的下载链接");
                        return;
                    }
                    String trimmedUrl = url.trim();
                    final String fileName = WebDownloadHelper.extractFileName(trimmedUrl, contentDisposition, mimeType);
                    final String resolvedMime = WebDownloadHelper.normalizeMimeType(fileName, mimeType);
                    if (trimmedUrl.startsWith("blob:")) {
                        String js = "(function(){"
                                + "try{"
                                + "fetch(" + JSONObject.quote(trimmedUrl) + ")"
                                + ".then(function(r){if(!r.ok)throw new Error('HTTP '+r.status);return r.blob();})"
                                + ".then(function(b){"
                                + "var rd=new FileReader();"
                                + "rd.onloadend=function(){"
                                + "if(rd.result&&window.LegadoCompanion&&window.LegadoCompanion.saveDownloadedDataUrl){"
                                + "window.LegadoCompanion.saveDownloadedDataUrl(String(rd.result)," + JSONObject.quote(fileName) + ",b.type||" + JSONObject.quote(resolvedMime) + ");"
                                + "}else if(window.LegadoCompanion&&window.LegadoCompanion.onWebDownloadFailed){"
                                + "window.LegadoCompanion.onWebDownloadFailed('读取截图数据失败');"
                                + "}"
                                + "};"
                                + "rd.onerror=function(){"
                                + "if(window.LegadoCompanion&&window.LegadoCompanion.onWebDownloadFailed){"
                                + "window.LegadoCompanion.onWebDownloadFailed('读取文件数据失败');"
                                + "}"
                                + "};"
                                + "rd.readAsDataURL(b);"
                                + "})"
                                + ".catch(function(e){"
                                + "if(window.LegadoCompanion&&window.LegadoCompanion.onWebDownloadFailed){"
                                + "window.LegadoCompanion.onWebDownloadFailed((e&&e.message)?e.message:'导出失败');"
                                + "}"
                                + "});"
                                + "}catch(e){"
                                + "if(window.LegadoCompanion&&window.LegadoCompanion.onWebDownloadFailed){"
                                + "window.LegadoCompanion.onWebDownloadFailed((e&&e.message)?e.message:'导出失败');"
                                + "}"
                                + "}"
                                + "})();";
                        wv.evaluateJavascript(js, null);
                        return;
                    }
                    if (trimmedUrl.startsWith("data:")) {
                        host.saveDataUrlInBackground(trimmedUrl, fileName, resolvedMime);
                        return;
                    }
                    if (!trimmedUrl.startsWith("http://") && !trimmedUrl.startsWith("https://")) {
                        host.toastErr("暂不支持保存该类型链接");
                        return;
                    }
                    DownloadManager.Request req = new DownloadManager.Request(Uri.parse(trimmedUrl));
                    String cookies = CookieManager.getInstance().getCookie(trimmedUrl);
                    if (cookies != null) req.addRequestHeader("Cookie", cookies);
                    if (userAgent != null) req.addRequestHeader("User-Agent", userAgent);
                    req.setTitle(fileName);
                    req.setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED);
                    req.setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, fileName);
                    DownloadManager dm = (DownloadManager) host.getSystemService(Context.DOWNLOAD_SERVICE);
                    if (dm != null) {
                        dm.enqueue(req);
                        host.toast("开始下载：" + fileName);
                    }
                } catch (Exception e) {
                    host.toastErr("下载失败：" + e.getMessage());
                }
            }
        });
    }


    void startActiveDeviceWatch(boolean immediate) {
        if (host.webView instanceof OfflineBoxView) return;
        if (host.activeDevice == null || host.isFinishing() || host.isDestroyed()) return;
        host.uiHandler.removeCallbacks(host.activeProbeTask);
        if (immediate) {
            host.uiHandler.post(host.activeProbeTask);
        } else {
            scheduleNextActiveProbe(host.ACTIVE_PROBE_INTERVAL_MS);
        }
    }

    void stopActiveDeviceWatch() {
        host.uiHandler.removeCallbacks(host.activeProbeTask);
    }

    void scheduleNextActiveProbe(long delayMs) {
        host.uiHandler.removeCallbacks(host.activeProbeTask);
        if (host.activeDevice != null && !host.appWentBackground && !host.isFinishing() && !host.isDestroyed()) {
            host.uiHandler.postDelayed(host.activeProbeTask, delayMs);
        }
    }

    void triggerActiveDeviceProbe() {
        if (host.webView instanceof OfflineBoxView) return;
        final DiscoveredDevice target = host.activeDevice;
        if (target == null || host.webContainer == null || host.webContainer.getVisibility() != View.VISIBLE
                || host.appWentBackground || host.isFinishing() || host.isDestroyed()) {
            return;
        }
        if (!host.activeProbeInFlight.compareAndSet(false, true)) {
            return;
        }
        final long gen = host.activeProbeGeneration;
        final long probeStartedAtMs = android.os.SystemClock.uptimeMillis();
        host.bgExecutor.execute(new Runnable() {
            @Override
            public void run() {
                boolean reachable = false;
                try {
                    reachable = KindleBoxApi.isDeviceReachable(
                            target.ip, target.port, target.deviceId, host.ACTIVE_PROBE_TIMEOUT_MS);
                } finally {
                    final boolean finalReachable = reachable;
                    host.runOnUiThread(new Runnable() {
                        @Override
                        public void run() {
                            host.activeProbeInFlight.set(false);
                            android.util.Log.i("LBNative", "probe reachable=" + finalReachable + " online=" + host.activeDeviceOnline
                                    + " streak=" + host.activeProbeFailStreak + " staleVsPage=" + (probeStartedAtMs < host.lastWebPageFinishedAtMs));
                            if (host.isFinishing() || host.isDestroyed() || gen != host.activeProbeGeneration || host.activeDevice == null) {
                                return;
                            }
                            if (finalReachable) {
                                boolean wasOffline = !host.activeDeviceOnline;
                                host.activeProbeFailStreak = 0;
                                host.activeDeviceOnline = true;
                                synchronized (host.onlineMap) {
                                    host.onlineMap.put(target.deviceId, target);
                                }
                                updateWebNativeStatusDot(true);
                                if (wasOffline) {
                                    if (host.webErrorOverlay != null && host.webErrorOverlay.getVisibility() == View.VISIBLE) {
                                        host.webErrorOverlay.setVisibility(View.GONE);
                                    }
                                    pushWebConnectionState(true);
                                    BoundDevice latest = host.store != null ? host.store.findById(target.deviceId) : null;
                                    String tok = latest != null && latest.clientToken != null ? latest.clientToken : "";
                                    host.triggerPendingReaderSync(target, tok, false);
                                }
                                scheduleNextActiveProbe(host.ACTIVE_PROBE_INTERVAL_MS);
                            } else {
                                if (probeStartedAtMs < host.lastWebPageFinishedAtMs) {
                                    // Probe began before the page (re)loaded fine; its failure is stale.
                                    scheduleNextActiveProbe(host.ACTIVE_PROBE_FAST_RETRY_MS);
                                    return;
                                }
                                host.activeProbeFailStreak++;
                                if (host.activeDeviceOnline && host.activeProbeFailStreak < 2) {
                                    scheduleNextActiveProbe(host.ACTIVE_PROBE_FAST_RETRY_MS);
                                    return;
                                }
                                boolean wasOnline = host.activeDeviceOnline;
                                host.activeDeviceOnline = false;
                                synchronized (host.onlineMap) {
                                    host.onlineMap.remove(target.deviceId);
                                }
                                updateWebNativeStatusDot(false);
                                if (wasOnline) {
                                    pushWebConnectionState(false);
                                }
                                scheduleNextActiveProbe(host.ACTIVE_PROBE_INTERVAL_MS);
                            }
                        }
                    });
                }
            }
        });
    }

    void updateWebNativeStatusDot(boolean online) {
        if (host.webStatusDot == null) return;
        GradientDrawable dotBg = new GradientDrawable();
        dotBg.setShape(GradientDrawable.OVAL);
        dotBg.setColor(online ? host.cOk : Color.parseColor("#EF4444"));
        host.webStatusDot.setBackground(dotBg);
    }

    void pushWebConnectionState(boolean online) {
        if (host.webView instanceof OfflineBoxView) return;
        android.util.Log.i("LBNative", "pushWebConnectionState online=" + online + " pageReady=" + host.webPageReady);
        if (host.webView == null || !host.webPageReady) return;
        host.webView.evaluateJavascript("window.onCompanionConnection && window.onCompanionConnection("
                + online + ")", null);
    }

    void registerNetworkCallback() {
        if (host.networkCallback != null) return;
        try {
            ConnectivityManager cm = (ConnectivityManager) host.getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm == null) return;
            ConnectivityManager.NetworkCallback cb = new ConnectivityManager.NetworkCallback() {
                @Override
                public void onAvailable(Network network) {
                    onSystemNetworkChanged();
                }

                @Override
                public void onLost(Network network) {
                    onSystemNetworkChanged();
                }
            };
            cm.registerDefaultNetworkCallback(cb);
            host.networkCallback = cb;
        } catch (Throwable ignored) {
        }
    }

    void unregisterNetworkCallback() {
        if (host.networkCallback == null) return;
        try {
            ConnectivityManager cm = (ConnectivityManager) host.getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm != null) {
                cm.unregisterNetworkCallback(host.networkCallback);
            }
        } catch (Throwable ignored) {
        } finally {
            host.networkCallback = null;
        }
    }

    void onSystemNetworkChanged() {
        host.uiHandler.post(new Runnable() {
            @Override
            public void run() {
                if (host.isFinishing() || host.isDestroyed() || host.appWentBackground) return;
                if (host.webContainer != null && host.webContainer.getVisibility() == View.VISIBLE && host.activeDevice != null) {
                    if (host.webView instanceof OfflineBoxView) return;
                    host.uiHandler.removeCallbacks(host.activeProbeTask);
                    host.uiHandler.postDelayed(host.activeProbeTask, 300L);
                } else if (host.homeHost != null && host.homeHost.getVisibility() == View.VISIBLE) {
                    host.uiHandler.removeCallbacks(host.netChangeHubRefreshTask);
                    host.uiHandler.postDelayed(host.netChangeHubRefreshTask, 500L);
                }
            }
        });
    }

    final class CompanionBridge {
        @JavascriptInterface
        public int getSafeBottomDp() {
            return host.getSafeBottomDp();
        }

        @JavascriptInterface
        public void notifyBridgeReady() {
            host.runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    host.webBridgeAcked = true;
                    if (host.webNativeTopBar != null) {
                        host.webNativeTopBar.setVisibility(View.GONE);
                        host.applyContainerInsets();
                        host.pushSafeAreaInsetToWeb();
                    }
                }
            });
        }

        @JavascriptInterface
        public void openDeviceSwitcher() {
            host.runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    host.showHubView();
                }
            });
        }

        @JavascriptInterface
        public void openQrScanner() {
            host.runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    host.openQrScannerWithPermission();
                }
            });
        }

        @JavascriptInterface
        public void openHub() {
            host.runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    host.showHubView();
                }
            });
        }

        @JavascriptInterface
        public void syncTheme(final String theme) {
            host.runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    boolean dark = "dark".equalsIgnoreCase(theme);
                    int bg = dark ? Color.parseColor("#0B0C0E") : Color.parseColor("#FFFFFF");
                    if (host.webContainer != null && host.webContainer.getVisibility() == View.VISIBLE) {
                        host.applySystemBarStyle(dark, bg);
                    }
                    if (host.webView != null) {
                        host.webView.setBackgroundColor(bg);
                    }
                }
            });
        }

        @JavascriptInterface
        public void syncShellColor(final String colorId) {
            host.runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    DiscoveredDevice cur = host.activeDevice;
                    if (cur != null && colorId != null && !colorId.trim().isEmpty()) {
                        String cid = colorId.trim();
                        if (cid.equals(host.resolveDeviceShellColorId(cur.deviceId))) return;
                        host.sessionShellColors.put(cur.deviceId, cid);
                        host.store.updateShellColor(cur.deviceId, cid);
                        if (host.portalTransition == null || !host.portalTransition.isAnimating()) host.renderHubList();
                    }
                }
            });
        }

        @JavascriptInterface
        public String getClientName() {
            return host.resolvePhoneDeviceName();
        }

        @JavascriptInterface
        public String getClientKey() {
            return host.store != null ? host.store.getOrCreateClientKey() : "";
        }

        @JavascriptInterface
        public void onClientTokenBound(final String token) {
            final String cleanTok = token != null ? token.trim() : "";
            if (cleanTok.isEmpty()) return;
            host.runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    DiscoveredDevice cur = host.activeDevice;
                    if (cur != null && host.store != null) {
                        host.store.saveClientToken(cur.deviceId, cleanTok, cur);
                    }
                }
            });
        }

        @JavascriptInterface
        public void saveDownloadedDataUrl(final String dataUrl, final String fileName, final String mimeType) {
            host.saveDataUrlInBackground(dataUrl, fileName, mimeType);
        }

        @JavascriptInterface
        public void shareImageDataUrl(final String dataUrl, final String fileName, final String mimeType) {
            host.shareImageDataUrlInBackground(dataUrl, fileName, mimeType);
        }

        @JavascriptInterface
        public void onWebDownloadFailed(final String reason) {
            host.runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    String msg = (reason != null && !reason.trim().isEmpty()) ? reason.trim() : "未知错误";
                    host.toastErr("保存失败：" + msg);
                }
            });
        }

        // Device pages (including older Kindle bundles) use bridge capability
        // checks. Only the isolated ShelfHost owns phone reading and caches.
        @JavascriptInterface
        public void syncLocalReaderNow() {
            final DiscoveredDevice cur = host.activeDevice;
            if (cur == null) return;
            final BoundDevice bound = host.store != null ? host.store.findById(cur.deviceId) : null;
            final String tok = bound != null && bound.clientToken != null ? bound.clientToken : "";
            host.triggerPendingReaderSync(cur, tok, true);
        }

    }

}
