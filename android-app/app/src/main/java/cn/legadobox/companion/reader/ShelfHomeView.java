package cn.legadobox.companion.reader;

import android.annotation.SuppressLint;
import android.content.Context;
import android.content.SharedPreferences;
import android.graphics.Bitmap;
import android.graphics.Color;
import android.net.Uri;
import android.util.Log;
import android.view.GestureDetector;
import android.view.HapticFeedbackConstants;
import android.view.MotionEvent;
import android.webkit.*;
import cn.legadobox.companion.install.AppSelfUpdateManager;
import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.store.DeviceStore;
import java.io.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.function.*;
import org.json.*;

/** The only page with access to ShelfHost is the bundled, network-isolated home. */
@SuppressLint({"SetJavaScriptEnabled", "ViewConstructor"})
public final class ShelfHomeView extends WebView {
    private static final String ROOT = "https://shelf.invalid/";
    private final ExecutorService worker = Executors.newSingleThreadExecutor();
    private final PocketLibrary library;
    private final GestureDetector shelfGestures;
    private final Consumer<String> cacheDiagnostics;
    private final SharedPreferences prefs;
    private final Consumer<Boolean> tabChanged;
    public interface OpenBook { void launch(String device, String book, int cover); }
    private final OpenBook open;
    private boolean capturing;
    private final BookCoverTransition.ReturnFrame returnFrame = new BookCoverTransition.ReturnFrame();
    private Bitmap returnSnapshot;
    private final Map<String, File> covers = new ConcurrentHashMap<>();
    private volatile Map<String, PocketLibrary.Entry> displayed = Collections.emptyMap();
    private volatile boolean reading, resumed, disposed;
    private volatile int epoch;
    private boolean loaded;
    private int topInset, bottomInset;

    public void setSafeArea(int topPx, int bottomPx) {
        if (topInset == topPx && bottomInset == bottomPx) return;
        topInset = topPx;
        bottomInset = bottomPx;
        if (loaded && !disposed) pushSafeArea();
    }

    private void pushSafeArea() {
        float density = getResources().getDisplayMetrics().density;
        evaluateJavascript("window.shelfEvent('insets',{top:" + (topInset / density)
                + ",bottom:" + (bottomInset / density) + "})", null);
    }

    private final Set<String> refreshed = new HashSet<>();

    public ShelfHomeView(Context context, DeviceStore devices, Supplier<ReaderSyncManager> managers,
                         Function<String, DiscoveredDevice> online, Consumer<Boolean> tabChanged,
                         OpenBook open) {
        super(context);
        // Observe the same touch stream as WebView. Android handles touch slop,
        // scroll and multi-touch cancellation even when the DOM replaces a cover.
        shelfGestures = new GestureDetector(context, new GestureDetector.SimpleOnGestureListener() {
            @Override public boolean onDown(MotionEvent event) { return true; }
            @Override public void onLongPress(MotionEvent event) {
                if (!loaded || !resumed || !reading || disposed || getWidth() <= 0 || getHeight() <= 0) return;
                float x = event.getX() / getWidth(), y = event.getY() / getHeight();
                evaluateJavascript("window.shelfHold && window.shelfHold(" + x + "," + y + ")", accepted -> {
                    if ("true".equals(accepted) && reading && resumed && !disposed)
                        performHapticFeedback(HapticFeedbackConstants.LONG_PRESS);
                });
            }
        });
        this.tabChanged = tabChanged;
        this.open = open;
        prefs = context.getSharedPreferences("reader_home", Context.MODE_PRIVATE);
        int start = prefs.getInt("startup", 0);
        reading = start == 1 || (start == 2 && prefs.getBoolean("reading", false));
        String version = AppSelfUpdateManager.getInstalledVersionName(context);
        cacheDiagnostics = msg -> Log.w("LBReader", "cache app=" + version + " " + msg);
        library = new PocketLibrary(LocalLibraryStore.shared(context), devices, managers, online);
        setBackgroundColor(Color.TRANSPARENT);
        setVerticalScrollBarEnabled(false);
        setHorizontalScrollBarEnabled(false);
        setOverScrollMode(OVER_SCROLL_NEVER);
        WebSettings settings = getSettings();
        settings.setAllowContentAccess(false);
        settings.setAllowFileAccess(false);
        settings.setJavaScriptEnabled(true);
        settings.setCacheMode(WebSettings.LOAD_NO_CACHE);
        setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest req) { return true; }
            @Override public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest req) {
                Uri uri = req.getUrl();
                if (uri.toString().startsWith(ROOT)) {
                    String path = uri.getPath();
                    try {
                        if ("/index.html".equals(path) || "/home.css".equals(path) || "/grid.css".equals(path) || "/home.js".equals(path)
                                || (path != null && path.matches("/home-[a-z0-9-]+\\.(css|js)"))) {
                            String type = path.endsWith(".css") ? "text/css" : path.endsWith(".js") ? "application/javascript" : "text/html";
                            return new WebResourceResponse(type, "UTF-8", context.getAssets().open("shelf" + path));
                        }
                        if ("/cover".equals(path)) {
                            File file = covers.get(uri.getQueryParameter("k"));
                            if (file != null) return new WebResourceResponse(LocalBookEngine.guessMimeType(file.getName()), null, new FileInputStream(file));
                        }
                    } catch (Exception ignored) {}
                }
                return new WebResourceResponse("text/plain", "UTF-8", 404, "Not found", null, null);
            }
        });
        addJavascriptInterface(new Bridge(), "ShelfHost");
        loadUrl(ROOT + "index.html");
    }

    // On Devices only the floating dock belongs to the WebView. Leave scrolling,
    // long press and the 3D device controls to the existing native page.
    @Override public boolean dispatchTouchEvent(MotionEvent ev) {
        if (!reading && ev.getActionMasked() == MotionEvent.ACTION_DOWN) {
            // Match the centered dock in home.css. Both sides belong to the native list.
            float dp = getResources().getDisplayMetrics().density;
            float half = Math.max(76 * dp, Math.min(107 * dp, getWidth() * 0.22f)) + 4 * dp;
            float dockBottom = Math.max(24 * dp, bottomInset + 16 * dp);
            float dockTop = getHeight() - dockBottom - 58 * dp;
            if (Math.abs(ev.getX() - getWidth() / 2f) > half
                    || ev.getY() < dockTop
                    || ev.getY() > getHeight() - dockBottom + 6 * dp) return false;
        }
        if (reading && loaded && resumed && !disposed) shelfGestures.onTouchEvent(ev);
        return super.dispatchTouchEvent(ev);
    }

    public boolean isReading() { return reading; }
    void prepareReturn(Bitmap snapshot) {
        if (!disposed && reading && !resumed) returnSnapshot = snapshot;
    }
    public void back() { emit("back", new JSONObject()); }

    private ReaderExitSync returning;

    public void readerReturning(String device, String book, boolean online) {
        returning = new ReaderExitSync(device, book, online);
    }

    public void readerSyncFinished(String device, String book) {
        if (returning == null || !book.equals(returning.skip(device, false, false))) return;
        if (loaded && reading && resumed) {
            try { submit(new JSONObject().put("op", "state")); }
            catch (JSONException ignored) {}
        }
    }

    public void foreground(boolean visible) {
        resumed = visible;
        if (!visible) {
            returning = null;
            returnFrame.clear();
            stopWork();
            onPause();
        } else {
            onResume();
            if (returnSnapshot != null && reading) returnFrame.show(this, returnSnapshot);
            returnSnapshot = null;
            if (loaded && reading) update(false);
        }
    }

    public void forgetDevice(String device) {
        if (disposed) return;
        worker.execute(() -> refreshed.remove(device));
    }

    public void discoveryComplete() {
        if (loaded && reading && resumed) update(false);
        else if (!disposed) worker.execute(refreshed::clear);
    }

    public void dispose() {
        disposed = true;
        returnSnapshot = null;
        returnFrame.clear();
        stopWork();
        worker.shutdownNow();
        removeJavascriptInterface("ShelfHost");
        destroy();
    }

    private void stopWork() {
        epoch++;
        library.cancel();
        if (loaded && !disposed) emit("stop", new JSONObject());
    }

    private void emit(String event, JSONObject obj) {
        int expected = epoch;
        String json = JSONObject.quote(obj.toString());
        post(() -> {
            if (!disposed && epoch == expected)
                evaluateJavascript("window.shelfEvent(" + JSONObject.quote(event) + ",JSON.parse(" + json + "))", null);
        });
    }

    private void selection(boolean next) {
        if (reading == next) return;
        reading = next;
        prefs.edit().putBoolean("reading", next).apply();
        tabChanged.accept(next);
        if (!next) {
            returnFrame.clear();
            stopWork();
        } else update(false);
    }

    private final class Bridge {
        @JavascriptInterface public void send(String message) {
            if (disposed || message == null || message.length() > 2_000_000) return;
            try {
                JSONObject cmd = new JSONObject(message);
                post(() -> {
                    if (disposed) return;
                    String op = cmd.optString("op");
                    try {
                        if ("ready".equals(op)) {
                            loaded = true;
                            pushSafeArea();
                            emit("init", new JSONObject().put("nativeHold", true).put("reading", reading).put("startup", prefs.getInt("startup", 0))
                                    .put("options", new JSONObject(prefs.getString("options", "{}"))));
                            if (reading && resumed) update(false);
                        } else if ("prefs".equals(op)) {
                            prefs.edit().putString("options", cmd.getJSONObject("options").toString())
                                    .putInt("startup", cmd.optInt("startup")).apply();
                        } else if (resumed && "tab".equals(op)) {
                            selection(cmd.optBoolean("reading"));
                        } else if (resumed && reading) {
                            if ("open".equals(op)) {
                                // Do not queue opening a local file behind a slow directory or bulk transfer.
                                PocketLibrary.Entry item = displayed.get(cmd.optString("key"));
                                if (item != null && library.devices.findById(item.device) != null) {
                                    if (capturing) return;
                                    capturing = true;
                                    int expected = epoch;
                                    BookCoverTransition.capture((android.app.Activity) getContext(), ShelfHomeView.this,
                                            cmd.optJSONObject("cover"), id -> {
                                                capturing = false;
                                                if (valid(expected)) open.launch(item.device, item.id, id);
                                            });
                                } else {
                                    emit("result", new JSONObject().put("op", "open").put("error", "书架已更新，请重新选择"));
                                }
                            } else if ("refresh".equals(op)) update(true);
                            else if ("abort".equals(op)) { stopWork(); submit(new JSONObject().put("op", "resumeQueue")); }
                            else submit(cmd);
                        }
                    } catch (JSONException ignored) {}
                });
            } catch (JSONException ignored) {}
        }
    }

    private void update(boolean manual) {
        if (!reading || !resumed || disposed) return;
        try {
            if (!manual) submit(new JSONObject().put("op", "state"));
            submit(new JSONObject().put("op", "refresh").put("manual", manual));
        } catch (JSONException ignored) {}
    }

    private void sendState() throws Exception {
        JSONObject state = library.state();
        JSONArray fonts = new JSONArray();
        for (ReaderModels.CachedFont font : library.store.listCachedFonts()) {
            if (font.downloaded) fonts.put(font.toJson());
        }
        state.put("fonts", fonts);
        displayed = new HashMap<>(library.entries);
        covers.putAll(library.covers);
        covers.keySet().retainAll(library.covers.keySet());
        emit("state", state);
    }

    private boolean valid(int expected) {
        return !disposed && reading && resumed && epoch == expected;
    }

    private void submit(JSONObject cmd) {
        ReaderExitSync exit = returning;
        int expected = epoch;
        worker.execute(() -> {
            if (!valid(expected)) return;
            String op = cmd.optString("op"), key = cmd.optString("key");
            JSONObject reply = new JSONObject();
            try {
                reply.put("op", op).put("key", key).put("ticket", cmd.optInt("ticket"));
                int[] last = {-1};
                library.begin(p -> {
                    if (!valid(expected) || p <= last[0]) return;
                    last[0] = p;
                    try { emit("progress", new JSONObject().put("key", key).put("value", Math.min(99, p))); }
                    catch (JSONException ignored) {}
                }, cacheDiagnostics);
                if (!valid(expected)) return;
                PocketLibrary.Entry e = library.entries.get(key);
                switch (op) {
                    case "state": sendState(); return;
                    case "resumeQueue": sendState(); emit("resumeQueue", new JSONObject()); return;
                    case "refresh":
                        boolean manual = cmd.optBoolean("manual");
                        reply.put("manual", manual);
                        boolean any = false, changed = false;
                        for (BoundDevice b : library.devices.list()) {
                            if (!valid(expected)) return;
                            boolean online = library.online.apply(b.deviceId) != null;
                            String skip = exit == null ? "" : exit.skip(b.deviceId, manual, online);
                            if (!online) {
                                refreshed.remove(b.deviceId);
                                continue;
                            }
                            any = true;
                            if (!manual && refreshed.contains(b.deviceId)) continue;
                            changed = true;
                            emit("refreshing", new JSONObject());
                            try {
                                library.refresh(b.deviceId, skip, manual);
                                refreshed.add(b.deviceId);
                            } catch (Exception ex) { reply.put("error", friendly(ex)); }
                        }
                        if (!changed && !manual) { emit("result", reply); return; }
                        if (manual && !any) reply.put("error", "请先连接 Kindle");
                        break;
                    case "cover":
                        String source = cmd.optString("coverFile");
                        reply.put("coverFile", source);
                        File file = e != null && e.coverFile.equals(source) ? library.loadCover(e) : null;
                        if (valid(expected)) {
                            if (file != null) covers.put(key, file);
                            emit("cover", reply.put("ok", file != null));
                        }
                        return;
                    case "fetch":
                        if (e == null) throw new IOException("书架已变化，请刷新");
                        String actual = library.fetch(e);
                        reply.put("source", actual);
                        if (!valid(expected)) return;
                        File local = library.store.getCoverFile(e.device, e.id);
                        if (local != null) covers.put(key, local);
                        JSONObject cached = library.cachedRow(e);
                        library.describeCover(cached, e, local);
                        reply.put("cached", cached);
                        break;
                    case "renew":
                        if (e == null) throw new IOException("请刷新书架后重试");
                        library.renew(e);
                        break;
                    case "removeFont":
                        String name = cmd.getString("name");
                        boolean known = false;
                        for (ReaderModels.CachedFont font : library.store.listCachedFonts()) {
                            if (font.downloaded && font.name.equals(name)) { known = true; break; }
                        }
                        if (!known || !library.store.deleteCachedFont(name)) throw new IOException("未能移除字体");
                        break;
                    case "clean":
                        JSONArray keys = cmd.getJSONArray("keys");
                        int count = 0;
                        for (int i = 0; i < keys.length() && valid(expected); i++) {
                            PocketLibrary.Entry item = library.entries.get(keys.getString(i));
                            if (item == null || item.book.optBoolean("localOnly")) continue;
                            synchronized (ReaderSyncManager.lockForBook(item.device, item.id)) {
                                if (library.store.evictOriginal(item.device, item.id)) count++;
                            }
                        }
                        reply.put("count", count);
                        break;
                    default: return;
                }
            } catch (Exception ex) {
                if ("cover".equals(op)) { if (valid(expected)) emit("cover", reply); return; }
                try {
                    if (ex instanceof PocketLibrary.CachePaused) {
                        reply.put("error", ex.getMessage()).put("pauseQueue", true);
                    } else reply.put("error", friendly(ex));
                } catch (JSONException ignored) {}
            }
            if (!valid(expected)) return;
            try {
                if (!"fetch".equals(op)) sendState();
            } catch (Exception ignored) {
                try { reply.put("error", "无法读取本机书架"); } catch (JSONException ignoredAgain) {}
            }
            if (valid(expected)) emit("result", reply);
        });
    }

    private static String friendly(Exception ex) {
        if (ex.getClass() == IOException.class && ex.getMessage() != null && ex.getMessage().matches("[\\p{IsHan}a-zA-Z0-9 ·、，。；（）：]+"))
            return ex.getMessage();
        return "连接失败，请检查网络和 Kindle 连接";
    }
}
