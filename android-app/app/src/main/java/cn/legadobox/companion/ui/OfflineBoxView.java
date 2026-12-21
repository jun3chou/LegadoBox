package cn.legadobox.companion.ui;

import android.annotation.SuppressLint;
import android.content.Context;
import android.content.res.AssetManager;
import android.net.Uri;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.reader.LocalBookEngine;
import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;
import org.json.JSONException;
import org.json.JSONObject;

/** A separate, bridge-free renderer. The saved origin is used only for DOM storage. */
public final class OfflineBoxView extends WebView {
    public interface BookOpener {
        void open(String bookId);
    }

    public interface CoverResolver {
        File resolve(String bookId);
    }

    public interface CacheActionHandler {
        void deleteBook(String bookId);
        void deleteFont(String fontName);
    }

    private final String origin;
    private final Runnable leave;
    private final BookOpener openBook;
    private final Runnable reconnect;
    private final CoverResolver coverResolver;
    private final CacheActionHandler cacheActions;

    static String originFor(BoundDevice device) {
        String ip = device.lastIp;
        if (ip == null || !ip.matches("[0-9]{1,3}(\\.[0-9]{1,3}){3}") || device.port > 65535) {
            return "https://offline.invalid";
        }
        for (String part : ip.split("\\.")) {
            if (Integer.parseInt(part) > 255) return "https://offline.invalid";
        }
        return device.baseUrl();
    }

    static String summary(BoundDevice saved) {
        try {
            return new JSONObject()
                    .put("deviceId", saved.deviceId)
                    .put("name", saved.displayName().equals(saved.lastIp) ? "Kindle" : saved.displayName())
                    .put("model", saved.model)
                    .put("modelCode", saved.modelCode)
                    .put("serialTail", saved.serialTail)
                    .put("firmware", saved.firmware)
                    .put("recent", saved.recentBookName)
                    .put("shelfCount", saved.shelfCount)
                    .put("lastSeen", saved.lastSeenUnix)
                    .put("trusted", saved.clientToken != null && !saved.clientToken.isEmpty())
                    .put("requirePin", saved.requirePin)
                    .toString();
        } catch (JSONException e) {
            throw new IllegalStateException(e);
        }
    }

    @android.annotation.SuppressLint("SetJavaScriptEnabled")
    public OfflineBoxView(Context context, BoundDevice saved, Runnable leave, Runnable ready) {
        this(context, saved, leave, ready, null, null, null);
    }

    @android.annotation.SuppressLint("SetJavaScriptEnabled")
    public OfflineBoxView(Context context, BoundDevice saved, Runnable leave, Runnable ready, String offlineLibraryJson, BookOpener openBook) {
        this(context, saved, leave, ready, offlineLibraryJson, openBook, null);
    }

    @android.annotation.SuppressLint("SetJavaScriptEnabled")
    public OfflineBoxView(Context context, BoundDevice saved, Runnable leave, Runnable ready, String offlineLibraryJson, BookOpener openBook, Runnable reconnect) {
        this(context, saved, leave, ready, offlineLibraryJson, openBook, reconnect, null, null);
    }

    @android.annotation.SuppressLint("SetJavaScriptEnabled")
    public OfflineBoxView(Context context, BoundDevice saved, Runnable leave, Runnable ready, String offlineLibraryJson, BookOpener openBook, Runnable reconnect, CoverResolver coverResolver, CacheActionHandler cacheActions) {
        this(context, saved, leave, ready, () -> offlineLibraryJson, openBook, reconnect, coverResolver, cacheActions);
    }

    @android.annotation.SuppressLint("SetJavaScriptEnabled")
    public OfflineBoxView(Context context, BoundDevice saved, Runnable leave, Runnable ready, java.util.function.Supplier<String> library, BookOpener openBook, Runnable reconnect, CoverResolver coverResolver, CacheActionHandler cacheActions) {
        super(context);
        origin = originFor(saved);
        this.leave = leave;
        this.openBook = openBook;
        this.reconnect = reconnect;
        this.coverResolver = coverResolver;
        this.cacheActions = cacheActions;
        final AssetManager assets = context.getAssets();
        final String deviceSummary = summary(saved);
        getSettings().setJavaScriptEnabled(true);
        getSettings().setDomStorageEnabled(true);
        getSettings().setAllowFileAccess(false);
        getSettings().setAllowContentAccess(false);
        getSettings().setBlockNetworkLoads(true);
        setWebViewClient(new WebViewClient() {
            @Override
            public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
                Uri url = request.getUrl();
                if ("GET".equals(request.getMethod()) && origin.equals(url.getScheme() + "://" + url.getAuthority())) {
                    String path = url.getPath();
                    try {
                        if (request.isForMainFrame() && "/".equals(path)) {
                            Map<String, String> headers = new HashMap<>();
                            headers.put("Cache-Control", "no-store");
                            headers.put("Content-Security-Policy", "default-src 'none'; script-src 'self' 'unsafe-inline'; "
                                    + "style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; "
                                    + "form-action 'none'; base-uri 'none'");
                            return new WebResourceResponse("text/html", "UTF-8", 200, "OK", headers,
                                    assets.open("offline/index.html"));
                        }
                        if ("/api/shelf/cover".equals(path) && OfflineBoxView.this.coverResolver != null) {
                            String fileParam = url.getQueryParameter("file");
                            if (fileParam != null && fileParam.startsWith("offline:")) {
                                String bookId = fileParam.substring("offline:".length()).trim();
                                File cover = !bookId.isEmpty() ? OfflineBoxView.this.coverResolver.resolve(bookId) : null;
                                if (cover != null && cover.isFile()) {
                                    Map<String, String> headers = new HashMap<>();
                                    headers.put("Cache-Control", "no-store");
                                    return new WebResourceResponse(
                                            LocalBookEngine.guessMimeType(cover.getName()),
                                            null, 200, "OK", headers, new FileInputStream(cover));
                                }
                            }
                            return new WebResourceResponse("text/plain", "UTF-8", 404, "Not Found", null, null);
                        }
                        if ("/assets/offline-device.js".equals(path)) {
                            // Chromium requests this on its IO worker, off the transition thread.
                            String json = library.get();
                            if (json == null || json.trim().isEmpty()) json = "{\"books\":{}}";
                            byte[] metadata = ("const savedDevice = " + deviceSummary
                                    + ";\nconst offlineLibrary = " + json + ";").getBytes(StandardCharsets.UTF_8);
                            Map<String, String> headers = new HashMap<>();
                            headers.put("Cache-Control", "no-store");
                            return new WebResourceResponse("application/javascript", "UTF-8", 200, "OK", headers,
                                    new ByteArrayInputStream(metadata));
                        }
                        if (path != null && path.matches("/assets/[a-z0-9-]+\\.(js|css|woff2)")) {
                            String file = url.getLastPathSegment();
                            String mime = file.endsWith(".css") ? "text/css"
                                    : file.endsWith(".js") ? "application/javascript" : "font/woff2";
                            return new WebResourceResponse(mime, "UTF-8",
                                    assets.open(file.equals("offline-entry.js") ? file : "offline/" + file));
                        }
                    } catch (IOException ignored) {
                        // Missing assets must never fall through to the device.
                    }
                }
                return new WebResourceResponse("text/plain", "UTF-8", 403, "Offline", null, null);
            }

            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                if (request.isForMainFrame()) {
                    Uri u = request.getUrl();
                    String urlStr = u != null ? u.toString() : "";
                    if ("box:devices".equals(urlStr)) {
                        leave.run();
                    } else if ("box:reconnect".equals(urlStr) || "box://reconnect".equals(urlStr)) {
                        if (OfflineBoxView.this.reconnect != null) {
                            OfflineBoxView.this.reconnect.run();
                        }
                    } else if ((urlStr.startsWith("box:read?") || urlStr.startsWith("box://read?"))
                            && OfflineBoxView.this.openBook != null) {
                        String bookId = parseReadBookId(u);
                        if (!bookId.isEmpty()) {
                            OfflineBoxView.this.openBook.open(bookId);
                        }
                    } else if ((urlStr.startsWith("box:delete-cache?") || urlStr.startsWith("box://delete-cache?"))
                            && OfflineBoxView.this.cacheActions != null) {
                        String bookId = parseQueryParam(u, "id");
                        if (!bookId.isEmpty()) {
                            OfflineBoxView.this.cacheActions.deleteBook(bookId);
                        }
                    } else if ((urlStr.startsWith("box:delete-font?") || urlStr.startsWith("box://delete-font?"))
                            && OfflineBoxView.this.cacheActions != null) {
                        String fontName = parseQueryParam(u, "name");
                        if (!fontName.isEmpty()) {
                            OfflineBoxView.this.cacheActions.deleteFont(fontName);
                        }
                    }
                }
                return true;
            }

            @Override
            public void onPageFinished(WebView view, String url) {
                if (isAttachedToWindow()) ready.run();
            }
        });
    }

    public void open() {
        loadUrl(origin + "/#status");
    }

    static String parseReadBookId(Uri uri) {
        return parseQueryParam(uri, "id");
    }

    static String parseQueryParam(Uri uri, String key) {
        if (uri == null || key == null || key.isEmpty()) return "";
        try {
            String raw = uri.toString();
            if (raw.startsWith("box://") && uri.isHierarchical()) {
                String v = uri.getQueryParameter(key);
                return v != null ? v.trim() : "";
            }
            String prefix = key + "=";
            int q = raw.indexOf('?');
            if (q >= 0 && q + 1 < raw.length()) {
                String query = raw.substring(q + 1);
                for (String pair : query.split("&")) {
                    if (pair.startsWith(prefix)) {
                        String decoded = Uri.decode(pair.substring(prefix.length()));
                        return decoded != null ? decoded.trim() : "";
                    }
                }
            }
        } catch (Throwable ignored) {
        }
        return "";
    }

    public void back() {
        if (canGoBack()) goBack();
        else leave.run();
    }
}
