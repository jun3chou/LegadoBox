package cn.legadobox.companion.reader;

import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.store.DeviceStore;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.function.*;
import org.json.*;

/** Runs on the home screen's single worker. Each book always retains its Kindle identity. */
final class PocketLibrary {
    final LocalLibraryStore store;
    final DeviceStore devices;
    final Supplier<ReaderSyncManager> managers;
    final Function<String, DiscoveredDevice> online;
    final Map<String, File> covers = new HashMap<>();
    final Map<String, Entry> entries = new LinkedHashMap<>();
    private volatile ReaderSyncManager sync;
    private volatile int generation;
    private int session;

    static final class Entry {
        final String device, id, key, coverFile;
        final JSONObject book;
        final long shelfAt;

        Entry(String device, JSONObject book) throws JSONException {
            this(device, book, 0);
        }

        Entry(String device, JSONObject book, long shelfAt) throws JSONException {
            this.shelfAt = shelfAt;
            this.device = device;
            this.book = book;
            id = book.getString("id");
            coverFile = book.optBoolean("hasCover") ? book.optString("coverFile").trim() : "";
            key = device.length() + ":" + device + id;
        }
    }

    PocketLibrary(LocalLibraryStore store, DeviceStore devices,
                  Supplier<ReaderSyncManager> managers, Function<String, DiscoveredDevice> online) {
        this.store = store;
        this.devices = devices;
        this.managers = managers;
        this.online = online;
    }

    void begin(IntConsumer listener, Consumer<String> diagnostics) {
        session = generation;
        sync = managers.get();
        sync.observeTransfer(listener, diagnostics);
    }

    void cancel() {
        generation++;
        ReaderSyncManager manager = sync;
        if (manager != null) manager.cancelTransfer();
    }

    void check() throws InterruptedIOException {
        if (session != generation || Thread.currentThread().isInterrupted()) throw new InterruptedIOException();
    }

    private JSONObject request(String device, String path, JSONObject body) throws Exception {
        check();
        BoundDevice bound = devices.findById(device);
        DiscoveredDevice live = online.apply(device);
        if (bound == null || live == null || !device.equals(live.deviceId)) throw new IOException("请先连接对应 Kindle");
        JSONObject result = sync.shelfRequest(live, bound.clientToken, path, body);
        check();
        return result;
    }

    private static void write(File file, JSONObject data) throws IOException {
        LocalLibraryStore.writeAtomic(file, data.toString().getBytes(StandardCharsets.UTF_8));
    }

    void saveShelf(String device, JSONObject shelf) throws IOException {
        write(store.shelfFile(device), shelf);
        store.syncShelfMetadata(device, shelf);
        store.invalidateLibrary();
    }

    void refresh(String device, String skipBook, boolean manual) throws Exception {
        // Same reconciliation as entering the device. Let the reader handle conflicts.
        List<String> pendingBooks = store.listPendingSyncBookIds(device);
        boolean incomplete = false;
        String pendingMessage = null;
        for (String bookId : pendingBooks) {
            if (bookId.equals(skipBook)) continue;
            check();
            DiscoveredDevice live = online.apply(device);
            BoundDevice bound = devices.findById(device);
            if (live == null || bound == null) return;
            ReaderModels.SyncResult result = sync.syncBookWithKindle(live, bound.clientToken, bookId, null, true);
            if (manual && !result.ok) {
                incomplete = true;
                if (pendingMessage == null && !result.message.isEmpty()) pendingMessage = result.message;
            }
            if (result.needsAuth || result.unreachable) break;
        }
        long requestedAt = System.currentTimeMillis();
        JSONObject shelf = request(device, "/api/shelf", null);
        JSONArray books = shelf.getJSONArray("items");
        for (int i = 0; i < books.length(); i++) {
            JSONObject b = books.getJSONObject(i);
            b.remove("intro");
            b.remove("context");
            b.remove("davProfile");
            b.remove("davFile");
        }
        shelf.put("updated", requestedAt);
        saveShelf(device, shelf);
        if (incomplete) {
            throw new IOException(pendingMessage != null ? pendingMessage : "部分阅读记录未同步，请打开对应书籍处理");
        }
    }

    static boolean eligible(JSONObject b) {
        return b.optBoolean("isLocal") && b.optBoolean("hasLocalFile") && !b.optBoolean("pageMode")
                && b.optString("bookUrl").startsWith("local://") && !b.optString("id").isEmpty();
    }

    // Native shelf files can contain seconds or milliseconds. Compare both
    // sources in milliseconds without changing any stored reading position.
    static long openedMillis(long value) {
        if (value <= 0) return 0;
        return value < 1_000_000_000_000L ? value * 1000L : value;
    }

    JSONObject state() throws Exception {
        JSONArray devs = new JSONArray(), rows = new JSONArray();
        entries.clear();
        covers.clear();
        for (BoundDevice bound : devices.list()) {
            String device = bound.deviceId;
            JSONObject shelf = LocalLibraryStore.readJsonObject(store.shelfFile(device));
            JSONObject dev = new JSONObject().put("device", device).put("label", bound.displayName())
                    .put("live", online.apply(device) != null);
            devs.put(dev);
            Map<String, JSONObject> books = new LinkedHashMap<>();
            if (shelf != null) {
                dev.put("updated", shelf.optLong("updated")).put("groups", shelf.optJSONArray("groups"));
                JSONArray items = shelf.optJSONArray("items");
                for (int i = 0; items != null && i < items.length(); i++) {
                    JSONObject b = items.optJSONObject(i);
                    if (b != null && eligible(b)) books.put(b.getString("id"), b);
                }
            }
            Map<String, CachedBookMeta> local = new HashMap<>();
            for (CachedBookMeta m : store.listCachedBooks(device)) {
                local.put(m.bookId, m);
                if (!books.containsKey(m.bookId)) books.put(m.bookId, new JSONObject().put("id", m.bookId)
                        .put("name", m.name).put("author", m.author).put("fileSize", m.fileSize).put("localOnly", true));
            }
            for (JSONObject b : books.values()) {
                Entry e = new Entry(device, b, shelf == null ? 0 : shelf.optLong("updated"));
                entries.put(e.key, e);
                CachedBookMeta m = local.get(e.id);
                if (m != null || store.bookDir(device, e.id).isDirectory()) {
                    File cover = store.getCoverFile(device, e.id);
                    if (cover != null) covers.put(e.key, cover);
                }
                JSONObject row = new JSONObject().put("key", e.key).put("device", device).put("name", b.optString("name"))
                        .put("author", b.optString("author")).put("size", b.optLong("fileSize")).put("groups", b.optJSONArray("groupIds"))
                        .put("edition", b.optString("bookUrl")).put("localOnly", b.optBoolean("localOnly"))
                        .put("ready", m != null).put("hasCover", !e.coverFile.isEmpty()).put("coverFile", e.coverFile)
                        .put("last", openedMillis(b.optLong("lastOpened"))).put("pc", Math.max(0, ShelfProgress.percent(b)))
                        .put("chapter", b.optString("chapterTitle"));
                describeCover(row, e, covers.get(e.key));
                if (m != null) populateCached(row, e, m);
                rows.put(row);
            }
        }
        return new JSONObject().put("devices", devs).put("rows", rows);
    }

    private void populateCached(JSONObject row, Entry e, CachedBookMeta m) throws Exception {
        ShelfProgress display = store.displayProgress(e.device, m, e.book, e.shelfAt);
        boolean dirty = m.progressDirty || m.annotationsDirty || store.hasDirtyReadingTime(e.device, e.id);
        row.put("ready", true).put("pc", display.percent).put("chapter", display.title)
                .put("cached", m.cachedAt).put("last", Math.max(openedMillis(m.lastOpenedAt), openedMillis(e.book.optLong("lastOpened"))))
                .put("size", store.getBookFile(e.device, e.id, m.format).length())
                .put("dirty", dirty);
    }

    JSONObject cachedRow(Entry e) throws Exception {
        CachedBookMeta meta = store.getBookMeta(e.device, e.id);
        if (meta == null || !store.getBookFile(e.device, e.id, meta.format).isFile()) throw new IOException("缓存未完成");
        JSONObject row = new JSONObject().put("key", e.key);
        populateCached(row, e, meta);
        return row;
    }

    void describeCover(JSONObject row, Entry e, File file) throws JSONException {
        row.put("cover", file != null);
        row.put("coverSource", file == null ? "" : store.coverSource(e.device, e.id));
    }

    File loadCover(Entry e) throws Exception {
        check();
        DiscoveredDevice dev = online.apply(e.device);
        BoundDevice bound = devices.findById(e.device);
        if (dev == null || bound == null || e.coverFile.isEmpty()) return null;
        sync.cacheCoverForBook(dev, bound.clientToken, e.id, e.coverFile, true, "", true);
        return e.coverFile.equals(store.coverSource(e.device, e.id)) ? store.getCoverFile(e.device, e.id) : null;
    }

    // Manual refresh only. Keep the old file until the normal conditional
    // download succeeds, and never replace the user's only original.
    void renew(Entry e) throws Exception {
        synchronized (ReaderSyncManager.lockForBook(e.device, e.id)) {
            check();
            BoundDevice bound = devices.findById(e.device);
            DiscoveredDevice live = online.apply(e.device);
            if (bound == null || live == null || e.book.optBoolean("localOnly"))
                throw new IOException("请先连接原 Kindle");
            if (store.getBookFileIfPresent(e.device, e.id) == null)
                throw new IOException("请先缓存原书");
            checkCacheResult(sync.cacheBookFromKindle(live, bound.clientToken, e.id));
        }
    }

    static final class CachePaused extends IOException {
        CachePaused(String message) { super(message); }
    }

    static void checkCacheResult(ReaderSyncManager.CacheResult result) throws IOException {
        if (result.ok) return;
        if (result.pauseQueue) throw new CachePaused(result.error);
        throw new IOException(result.error);
    }

    String fetch(Entry e) throws Exception {
        BoundDevice bound = devices.findById(e.device);
        if (bound == null) throw new IOException("设备已移除");
        synchronized (ReaderSyncManager.lockForBook(e.device, e.id)) {
            check();
            if (store.getBookFileIfPresent(e.device, e.id) != null && store.getBookMeta(e.device, e.id) != null) return "local";
            DiscoveredDevice live = online.apply(e.device);
            if (live == null || !e.device.equals(live.deviceId)) throw new IOException("请等待 Kindle 上线");
            checkCacheResult(sync.cacheBookFromKindle(live, bound.clientToken, e.id));
            return "kindle";
        }
    }
}
