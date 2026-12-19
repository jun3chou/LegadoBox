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
import java.io.ByteArrayInputStream;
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

    private final String origin;
    private final Runnable leave;
    private final BookOpener openBook;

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

    @SuppressLint("SetJavaScriptEnabled")
    public OfflineBoxView(Context context, BoundDevice saved, Runnable leave, Runnable ready) {
        this(context, saved, leave, ready, null, null);
    }

    @SuppressLint("SetJavaScriptEnabled")
    public OfflineBoxView(Context context, BoundDevice saved, Runnable leave, Runnable ready, String offlineLibraryJson, BookOpener openBook) {
        super(context);
        origin = originFor(saved);
        this.leave = leave;
        this.openBook = openBook;
        final AssetManager assets = context.getAssets();
        final String libLiteral = (offlineLibraryJson != null && !offlineLibraryJson.trim().isEmpty())
                ? offlineLibraryJson.trim()
                : "{\"books\":{}}";
        final byte[] metadata = ("const savedDevice = " + summary(saved) + ";\nconst offlineLibrary = " + libLiteral + ";")
                .getBytes(StandardCharsets.UTF_8);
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
                                    + "style-src 'self' 'unsafe-inline'; img-src data: blob:; font-src 'self'; "
                                    + "form-action 'none'; base-uri 'none'");
                            return new WebResourceResponse("text/html", "UTF-8", 200, "OK", headers,
                                    assets.open("offline/index.html"));
                        }
                        if ("/assets/offline-device.js".equals(path)) {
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
                    } else if ((urlStr.startsWith("box:read?") || urlStr.startsWith("box://read?"))
                            && OfflineBoxView.this.openBook != null) {
                        String bookId = parseReadBookId(u);
                        if (!bookId.isEmpty()) {
                            OfflineBoxView.this.openBook.open(bookId);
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
        if (uri == null) return "";
        try {
            String raw = uri.toString();
            if (raw.startsWith("box://read?") && uri.isHierarchical()) {
                String id = uri.getQueryParameter("id");
                return id != null ? id.trim() : "";
            }
            if (raw.startsWith("box:read?") || raw.startsWith("box://read?")) {
                int q = raw.indexOf('?');
                if (q >= 0 && q + 1 < raw.length()) {
                    String query = raw.substring(q + 1);
                    for (String pair : query.split("&")) {
                        if (pair.startsWith("id=")) {
                            String decoded = Uri.decode(pair.substring(3));
                            return decoded != null ? decoded.trim() : "";
                        }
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
