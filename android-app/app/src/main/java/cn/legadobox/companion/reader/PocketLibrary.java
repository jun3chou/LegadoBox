package cn.legadobox.companion.reader;

import cn.legadobox.companion.model.DeviceModels.BoundDevice;
import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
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
    final ShelfVault vault;
    final Supplier<ReaderSyncManager> managers;
    final Function<String,DiscoveredDevice> online;
    final Map<String,File> covers = new HashMap<>();
    final Map<String,Entry> entries = new LinkedHashMap<>();
    final Map<String,JSONObject> listings = new HashMap<>();
    private JSONObject secrets;
    private volatile ReaderSyncManager sync;
    private volatile ShelfDav dav;
    private volatile int generation;
    private int session;
    private IntConsumer progress;

    static final class Entry {
        final String device, id, key, coverFile;
        final JSONObject book;
        final long shelfAt;
        String remote = "";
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

    PocketLibrary(LocalLibraryStore store, DeviceStore devices, ShelfVault vault,
                  Supplier<ReaderSyncManager> managers, Function<String,DiscoveredDevice> online) {
        this.store = store;
        this.devices = devices;
        this.vault = vault;
        this.managers = managers;
        this.online = online;
    }

    void begin(IntConsumer listener, Consumer<String> diagnostics) {
        session = generation;
        progress = listener;
        sync = managers.get();
        sync.observeTransfer(listener, diagnostics);
        dav = null;
    }

    void cancel() {
        generation++;
        ShelfDav d = dav;
        ReaderSyncManager manager = sync;
        if (d != null) d.cancel();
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


    private File outline(Entry e) { return new File(new File(store.deviceDir(e.device), "outlines"), LocalLibraryStore.safeSegment(e.id) + ".json"); }
    private static void write(File file, JSONObject data) throws IOException {
        LocalLibraryStore.writeAtomic(file, data.toString().getBytes(StandardCharsets.UTF_8));
    }

    private JSONObject secrets() throws Exception {
        if (secrets == null) secrets = vault.load();
        return secrets;
    }

    private String profile(String device) throws Exception {
        return secrets().getJSONObject("links").optString(device);
    }

    private JSONObject config(String id) throws Exception {
        return secrets().getJSONObject("profiles").getJSONObject(id);
    }

    static JSONObject publicConfig(JSONObject cfg) throws JSONException {
        return new JSONObject().put("url", cfg.optString("url")).put("dir", cfg.optString("dir"))
                .put("user", cfg.optString("user")).put("dual",cfg.optBoolean("dual"));
    }

    static final String PHONE = "@phone";
    private final Map<String,String> cloudFiles = new LinkedHashMap<>();
    private String cloudProfile = "";
    private ShelfDav directory;

    JSONArray cloudList(String device) throws Exception {
        String id = profile(device);
        ShelfDav client = dav = new ShelfDav(config(id));
        check();
        JSONObject files = client.list();
        check();
        listings.put(id,files);
        remap(id,files);
        directory = client;
        cloudProfile = id;
        cloudFiles.clear();
        JSONArray items = new JSONArray();
        for (Iterator<String> it = files.keys(); it.hasNext();) {
            String file = it.next(), token = UUID.randomUUID().toString();
            cloudFiles.put(token,file);
            items.put(new JSONObject().put("id",token).put("file",file).put("size",files.optLong(file))
                    .put("deletable",client.revisions.containsKey(file)));
        }
        return items;
    }

    // Reuse verified chapter maps even with the Kindle offline.
    private void remap(String id, JSONObject files) throws Exception {
        ShelfDav.Directory index = new ShelfDav.Directory(files);
        for (BoundDevice bound : devices.list()) {
            String device = bound.deviceId;
            if (!id.equals(profile(device))) continue;
            JSONObject shelf = LocalLibraryStore.readJsonObject(store.shelfFile(device));
            JSONArray books = shelf==null ? null : shelf.optJSONArray("items");
            if (books==null) continue;
            boolean changed = false;
            for (int i=0; i<books.length(); i++) {
                JSONObject book = books.getJSONObject(i);
                if (!eligible(book)) continue;
                String file = index.candidate(book);
                if (!file.isEmpty()) {
                    Entry candidate = new Entry(device,book);
                    if (!matches(candidate,LocalLibraryStore.readJsonObject(outline(candidate)))) file = "";
                }
                if (file.equals(book.optString("davFile")) && (file.isEmpty() || id.equals(book.optString("davProfile")))) continue;
                changed = true;
                book.remove("davProfile");
                book.remove("davFile");
                if (!file.isEmpty()) book.put("davProfile",id).put("davFile",file);
            }
            if (changed) saveShelf(device,shelf);
        }
    }

    String cloudFile(JSONObject cmd, String token) throws Exception {
        check();
        String file = cloudFiles.get(token);
        if (file==null || directory==null || !cloudProfile.equals(profile(cmd.getString("device")))
                || !listings.containsKey(cloudProfile) || !listings.get(cloudProfile).has(file))
            throw new IOException("云端书库已变化，请刷新后重试");
        dav = directory;
        return file;
    }

    void export(JSONObject cmd, OutputStream out) throws Exception {
        String file = cloudFile(cmd,cmd.getString("token"));
        directory.exportOriginal(file,listings.get(cloudProfile).optLong(file),out,progress);
        check();
    }

    void deleteCloud(JSONObject cmd, JSONObject reply) throws Exception {
        if (!cmd.optBoolean("confirmed")) throw new IOException("请确认删除云端原书");
        JSONArray tokens = cmd.getJSONArray("tokens"), removed = new JSONArray();
        reply.put("removed",removed);
        try {
            for (int i=0; i<tokens.length(); i++) {
                String token = tokens.getString(i), file = cloudFile(cmd,token);
                directory.deleteOriginal(file,directory.revisions.get(file));
                listings.get(cloudProfile).remove(file);
                cloudFiles.remove(token);
                removed.put(token);
            }
        } finally {
            if (removed.length()>0) remap(cloudProfile,listings.get(cloudProfile));
        }
    }

    static final class PendingSync extends IOException {
        PendingSync(String message) { super(message); }
    }

    void retryRecords(JSONArray keys) throws Exception {
        int failed = 0;
        boolean connFailed = false;
        for (int i=0;i<keys.length();i++) {
            check();
            Entry e = entries.get(keys.getString(i));
            if (e==null) { failed++; continue; }
            BoundDevice bound = devices.findById(e.device);
            if (bound==null) { failed++; continue; }
            ReaderModels.SyncResult result = sync.syncReader(e.device,online.apply(e.device),bound.clientToken,e.id,null,true);
            if (!result.ok || result.needsAttention()) {
                failed++;
                if (result.cloudConnectionFailed) connFailed = true;
            }
        }
        if (failed>0) {
            if (connFailed) throw new IOException(failed+" 本未同步，请检查 WebDAV 连接或打开对应书籍处理");
            throw new PendingSync(failed+" 本未同步，请打开对应书籍处理");
        }
    }

    static String resolvePassword(JSONObject cmd, JSONObject profiles) throws IOException {
        String password = cmd.optString("password");
        String editId = cmd.optString("editProfile");
        if (password.isEmpty() && !editId.isEmpty() && profiles.has(editId)) {
            JSONObject existing = profiles.optJSONObject(editId);
            if (existing == null) return password;
            String oldUrl = existing.optString("url").trim().replaceAll("/+$", "");
            String newUrl = cmd.optString("url").trim().replaceAll("/+$", "");
            String oldUser = existing.optString("user").trim();
            String newUser = cmd.optString("user").trim();
            if (!oldUrl.equals(newUrl) || !oldUser.equals(newUser))
                throw new IOException("修改服务地址或账号时请重新输入密码");
            return existing.optString("password");
        }
        return password;
    }

    static String buildDirtyLabel(boolean dirtyProg, boolean dirtyAnn, boolean dirtyTime, boolean dirtyCloud) {
        List<String> parts = new ArrayList<>();
        if (dirtyProg) parts.add("进度");
        if (dirtyAnn) parts.add("划线笔记");
        if (dirtyTime) parts.add("阅读时长");
        if (parts.isEmpty() && dirtyCloud) parts.add("云端记录");
        if (parts.isEmpty()) return "";
        return parts.size() == 2
                ? parts.get(0) + "与" + parts.get(1) + "待同步"
                : String.join("、", parts) + "待同步";
    }

    void testDav(JSONObject cmd) throws Exception {
        JSONObject cfg = publicConfig(cmd).put("password",resolvePassword(cmd,secrets().getJSONObject("profiles")));
        dav = new ShelfDav(cfg);
        check();
        dav.list();
        check();
    }

    void configure(JSONObject cmd) throws Exception {
        String device = cmd.getString("device");
        boolean standalone = PHONE.equals(device);
        if (!standalone && !cmd.optBoolean("remove") && devices.findById(device)==null) throw new IOException("设备已移除");
        JSONObject next = new JSONObject(secrets().toString());
        JSONObject profiles = next.getJSONObject("profiles"), links = next.getJSONObject("links");
        String id = cmd.optString("profile");
        JSONObject files = null;
        if (cmd.optBoolean("remove")) {
            if (!links.has(device)) return;
            links.remove(device);
        } else {
            JSONObject cfg;
            if (id.isEmpty()) {
                cfg = publicConfig(cmd).put("password", resolvePassword(cmd, profiles));
                id = UUID.randomUUID().toString();
            } else {
                cfg = profiles.getJSONObject(id);
            }
            if (standalone && cfg.optBoolean("dual")) {
                cfg = new JSONObject(cfg.toString()).put("dual",false);
                id = UUID.randomUUID().toString();
            }
            dav = new ShelfDav(cfg);
            check();
            files = dav.list();
            check();
            if (!standalone && devices.findById(device)==null) throw new IOException("设备已移除");
            profiles.put(id, cfg);
            links.put(device, id);
        }
        Set<String> active = new HashSet<>();
        for (Iterator<String> i = links.keys(); i.hasNext();) active.add(links.getString(i.next()));
        for (Iterator<String> i = profiles.keys(); i.hasNext();) {
            if (!active.contains(i.next())) i.remove();
        }
        if (!cmd.optBoolean("remove") && profiles.getJSONObject(id).optBoolean("dual"))
            PhoneHistory.reset(store,device);
        vault.save(next);
        secrets = next;
        listings.keySet().retainAll(active);
        cloudFiles.clear();
        directory = null;
        if (files != null) {
            listings.put(id, files);
            remap(id,files);
        }
    }

    private boolean matches(Entry e, JSONObject data) {
        return data != null && !e.book.optString("readerVersion").isEmpty()
                && data.optString("version").equals(e.book.optString("readerVersion"))
                && data.optString("bookUrl").equals(e.book.optString("bookUrl"))
                && data.optLong("fileSize") == e.book.optLong("fileSize")
                && data.optString("sha256").length() == 64;
    }

    void saveShelf(String device, JSONObject shelf) throws IOException {
        write(store.shelfFile(device), shelf);
        store.invalidateLibrary();
    }

    void backfillConfigured(String device) throws Exception {
        check();
        sync.backfillHistory(device,config(profile(device)));
    }

    // Home entry and explicit refresh only. No LAN probe when offline.
    void refreshCloud(String device, boolean manual, String skipBook) throws Exception {
        refreshCloud(device,manual,skipBook,Collections.emptySet());
    }

    private void refreshCloud(String device, boolean manual, String skipBook, Set<String> handled) throws Exception {
        BoundDevice bound=devices.findById(device);
        if (bound==null || !store.dualEnabled(device)) return;
        backfillConfigured(device);
        List<CachedBookMeta> cached=store.listCachedBooks(device);
        cached.sort(Comparator.comparingLong((CachedBookMeta m)->m.lastOpenedAt).reversed());
        String firstPending = null;
        for (int i=0;i<cached.size();i++) {
            check();
            CachedBookMeta m=cached.get(i);
            if (m.bookId.equals(skipBook) || handled.contains(m.bookId)) continue;
            if (!manual && i>0 && !m.progressDirty && !m.annotationsDirty
                    && !store.hasDirtyReadingTime(device,m.bookId) && !DualReaderSync.needsCloud(store,device,m.bookId)) continue;
            ReaderModels.SyncResult result=sync.syncReader(device,null,bound.clientToken,m.bookId,null,true);
            if ((!result.ok || result.partial) && result.dualConflict==null) {
                if (result.cloudConnectionFailed) throw new IOException(result.message);
                if (firstPending == null) firstPending = result.message.isEmpty() ? "部分阅读记录未同步，请查看待同步记录" : result.message;
            } else if (result.dualConflict != null && firstPending == null) {
                firstPending = "有冲突，请在阅读页选择版本";
            }
        }
        if (firstPending != null) throw new PendingSync(firstPending);
    }

    void refresh(String device, String skipBook, boolean manual) throws Exception {
        String id = profile(device);
        // Same reconciliation as entering the device. Let the reader handle conflicts.
        List<String> pendingBooks=store.listPendingSyncBookIds(device);
        Set<String> handled = new HashSet<>();
        boolean incomplete = false;
        boolean connFailed = false;
        String pendingMessage = null;
        for (String bookId : pendingBooks) {
            if (bookId.equals(skipBook)) continue;
            check();
            DiscoveredDevice live = online.apply(device);
            BoundDevice bound = devices.findById(device);
            if (live == null || bound == null) return;
            ReaderModels.SyncResult result = sync.syncBookWithKindle(live,bound.clientToken,bookId,null,true);
            if (manual) {
                handled.add(bookId);
                if (!result.ok || result.needsAttention()) {
                    incomplete = true;
                    if (result.cloudConnectionFailed) connFailed = true;
                    else if (pendingMessage == null && !result.message.isEmpty()) pendingMessage = result.message;
                }
            }
            if (result.needsAuth || result.unreachable) break;
        }
        long requestedAt = System.currentTimeMillis();
        JSONObject shelf = request(device, id.isEmpty() ? "/api/shelf" : "/api/shelf?reader=1", null);
        JSONArray books = shelf.getJSONArray("items");
        JSONObject old = LocalLibraryStore.readJsonObject(store.shelfFile(device));
        Map<String,JSONObject> prior = new HashMap<>();
        if (old != null) {
            JSONArray previous = old.optJSONArray("items");
            for (int i=0; previous != null && i<previous.length(); i++) {
                JSONObject b = previous.getJSONObject(i);
                prior.put(b.optString("id"), b);
            }
        }
        for (int i=0; i<books.length(); i++) {
            JSONObject b = books.getJSONObject(i), before = prior.get(b.optString("id"));
            b.remove("intro");
            b.remove("context");
            b.remove("davProfile");
            b.remove("davFile");
            if (!id.isEmpty() && before != null && id.equals(before.optString("davProfile"))
                    && before.optString("readerVersion").equals(b.optString("readerVersion"))
                    && before.optString("bookUrl").equals(b.optString("bookUrl"))) {
                b.put("davProfile", id).put("davFile", before.optString("davFile"));
            }
        }
        shelf.put("updated", requestedAt);
        saveShelf(device, shelf);
        if (id.isEmpty()) {
            if (incomplete) throw new PendingSync(pendingMessage != null ? pendingMessage : "部分阅读记录未同步，请查看待同步记录");
            return;
        }
        // A failed DAV request must never prevent saving the live LAN shelf.
        if (store.dualEnabled(device)) {
            // A manual pull also reconciles cached titles without local changes.
            // Pending titles just went through both endpoints in syncBookWithKindle.
            try {
                if (manual) refreshCloud(device,true,skipBook,handled);
                else if (pendingBooks.isEmpty()) refreshCloud(device,false,skipBook);
                else sync.backfillHistory(device,config(id));
            } catch (PendingSync pendingOnly) {
                incomplete = true;
                if (pendingMessage == null) pendingMessage = pendingOnly.getMessage();
            }
        }
        if (!listings.containsKey(id)) {
            dav = new ShelfDav(config(id));
            check();
            listings.put(id, dav.list());
        }
        ShelfDav.Directory files = new ShelfDav.Directory(listings.get(id));
        LinkedHashMap<String,Entry> pending = new LinkedHashMap<>();
        boolean oldServer = false;
        for (int i=0; i<books.length(); i++) {
            check();
            JSONObject b = books.getJSONObject(i);
            b.remove("davFile");
            b.remove("davProfile");
            if (!eligible(b)) continue;
            String file = files.candidate(b);
            if (file.isEmpty()) continue;
            if (b.optString("readerVersion").isEmpty()) { oldServer = true; continue; }
            Entry e = new Entry(device,b);
            e.remote = file;
            JSONObject info = LocalLibraryStore.readJsonObject(outline(e));
            if (matches(e,info)) {
                b.put("davProfile", id).put("davFile", file);
            } else {
                pending.put(e.id,e);
                if (pending.size() == 6) {
                    prepare(device,id,pending);
                    write(store.shelfFile(device),shelf);
                }
            }
        }
        if (!pending.isEmpty()) prepare(device,id,pending);
        write(store.shelfFile(device),shelf);
        if (oldServer) throw new IOException("请更新 LegadoBox Kindle 版以准备 WebDAV 原书");
        if (incomplete) {
            if (connFailed) throw new IOException("部分阅读记录未同步，请查看待同步记录");
            throw new PendingSync(pendingMessage != null ? pendingMessage : "部分阅读记录未同步，请查看待同步记录");
        }
    }

    private void prepare(String device, String profile, Map<String,Entry> pending) throws Exception {
        JSONObject data = request(device,"/api/reader/outlines",new JSONObject().put("ids",new JSONArray(pending.keySet())))
                .getJSONObject("outlines");
        for (Entry e : pending.values()) {
            JSONObject info = data.optJSONObject(e.id);
            if (!matches(e,info)) continue;
            write(outline(e),info);
            e.book.put("davProfile",profile).put("davFile",e.remote);
        }
        pending.clear();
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
        JSONArray devs = new JSONArray(), rows = new JSONArray(), profiles = new JSONArray();
        entries.clear();
        covers.clear();
        String warning = "";
        try {
            JSONObject saved = secrets().getJSONObject("profiles");
            for (Iterator<String> i = saved.keys(); i.hasNext();) {
                String id = i.next();
                profiles.put(publicConfig(saved.getJSONObject(id)).put("id", id));
            }
        } catch (Exception ex) { warning = "无法读取已保存的 WebDAV 凭据"; }
        for (BoundDevice bound : devices.list()) {
            String device = bound.deviceId;
            String link = secrets == null ? "" : profile(device);
            JSONObject shelf = LocalLibraryStore.readJsonObject(store.shelfFile(device));
            JSONObject dev = new JSONObject().put("device",device).put("label",bound.displayName())
                    .put("live",online.apply(device)!=null).put("profile",link);
            devs.put(dev);
            Map<String,JSONObject> books = new LinkedHashMap<>();
            if (shelf != null) {
                dev.put("updated",shelf.optLong("updated")).put("groups",shelf.optJSONArray("groups"));
                JSONArray items = shelf.optJSONArray("items");
                for (int i=0;items!=null && i<items.length();i++) {
                    JSONObject b = items.optJSONObject(i);
                    if (b!=null && eligible(b)) books.put(b.getString("id"),b);
                }
            }
            Map<String,CachedBookMeta> local = new HashMap<>();
            for (CachedBookMeta m : store.listCachedBooks(device)) {
                local.put(m.bookId,m);
                if (!books.containsKey(m.bookId)) books.put(m.bookId,new JSONObject().put("id",m.bookId)
                        .put("name",m.name).put("author",m.author).put("fileSize",m.fileSize).put("localOnly",true));
            }
            for (JSONObject b : books.values()) {
                Entry e = new Entry(device,b,shelf == null ? 0 : shelf.optLong("updated"));
                entries.put(e.key,e);
                if (!link.isEmpty() && link.equals(b.optString("davProfile"))) e.remote = b.optString("davFile");
                CachedBookMeta m = local.get(e.id);
                if (m != null || store.bookDir(device,e.id).isDirectory()) {
                    File cover = store.getCoverFile(device,e.id);
                    if (cover!=null) covers.put(e.key,cover);
                }
                JSONObject row = new JSONObject().put("key",e.key).put("device",device).put("name",b.optString("name"))
                        .put("author",b.optString("author")).put("size",b.optLong("fileSize")).put("groups",b.optJSONArray("groupIds"))
                        .put("edition",b.optString("bookUrl")).put("cloud",!e.remote.isEmpty()).put("remote",e.remote).put("localOnly",b.optBoolean("localOnly"))
                        .put("ready",m!=null).put("hasCover",!e.coverFile.isEmpty()).put("coverFile",e.coverFile)
                        .put("last",openedMillis(b.optLong("lastOpened"))).put("pc",Math.max(0,ShelfProgress.percent(b)))
                        .put("chapter",b.optString("chapterTitle"));
                describeCover(row,e,covers.get(e.key));
                if (m!=null) populateCached(row,e,m);
                rows.put(row);
            }
        }
        return new JSONObject().put("phoneProfile",secrets==null ? "" : profile(PHONE)).put("devices",devs).put("rows",rows).put("profiles",profiles).put("warning",warning);
    }

    private void populateCached(JSONObject row, Entry e, CachedBookMeta m) throws Exception {
        ShelfProgress display = store.displayProgress(e.device,m,e.book,e.shelfAt);
        boolean dirtyProg = m.progressDirty;
        boolean dirtyAnn = m.annotationsDirty;
        boolean dirtyTime = store.hasDirtyReadingTime(e.device, e.id);
        boolean dirtyCloud = store.dualEnabled(e.device) && DualReaderSync.needsCloud(store, e.device, e.id);
        boolean dirty = dirtyProg || dirtyAnn || dirtyTime || dirtyCloud;
        row.put("ready",true).put("pc",display.percent).put("chapter",display.title)
                .put("cached",m.cachedAt).put("last",Math.max(openedMillis(m.lastOpenedAt),openedMillis(e.book.optLong("lastOpened"))))
                .put("size",store.getBookFile(e.device,e.id,m.format).length())
                .put("dirty",dirty).put("dirtyCloud",dirtyCloud);
        if (dirty) row.put("dirtyLabel",buildDirtyLabel(dirtyProg,dirtyAnn,dirtyTime,dirtyCloud));
    }

    JSONObject cachedRow(Entry e) throws Exception {
        CachedBookMeta meta = store.getBookMeta(e.device,e.id);
        if (meta==null || !store.getBookFile(e.device,e.id,meta.format).isFile()) throw new IOException("缓存未完成");
        JSONObject row = new JSONObject().put("key",e.key);
        populateCached(row,e,meta);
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
        sync.cacheCoverForBook(dev,bound.clientToken,e.id,e.coverFile,true,"",true);
        return e.coverFile.equals(store.coverSource(e.device,e.id)) ? store.getCoverFile(e.device,e.id) : null;
    }

    // Manual refresh only. Keep the old file until the normal conditional
    // download succeeds, and never replace the user's only original.
    void renew(Entry e) throws Exception {
        synchronized (ReaderSyncManager.lockForBook(e.device,e.id)) {
            check();
            BoundDevice bound = devices.findById(e.device);
            DiscoveredDevice live = online.apply(e.device);
            if (bound == null || live == null || e.book.optBoolean("localOnly"))
                throw new IOException("请先连接原 Kindle");
            if (store.getBookFileIfPresent(e.device,e.id) == null)
                throw new IOException("请先缓存原书");
            ReaderSyncManager.CacheResult result = sync.cacheBookFromKindle(live,bound.clientToken,e.id);
            checkCacheResult(result, false);
        }
    }

    static final class CachePaused extends IOException {
        CachePaused(String message) { super(message); }
    }

    static void checkCacheResult(ReaderSyncManager.CacheResult result, boolean hasCloud) throws IOException {
        if (result.ok || (hasCloud && !result.needsAuth)) return;
        if (result.pauseQueue) throw new CachePaused(result.error);
        throw new IOException(result.error);
    }

    String fetch(Entry e, JSONObject cmd, Consumer<String> changed) throws Exception {
        BoundDevice bound = devices.findById(e.device);
        if (bound==null) throw new IOException("设备已移除");
        String mode = cmd.optString("source","auto");
        synchronized (ReaderSyncManager.lockForBook(e.device,e.id)) {
            check();
            if (store.getBookFileIfPresent(e.device,e.id)!=null && store.getBookMeta(e.device,e.id)!=null) return "local";
            boolean cloud = !e.remote.isEmpty() && profile(e.device).equals(e.book.optString("davProfile"));
            if ("cloud".equals(mode) && (!cloud || !cmd.optString("file").equals(e.remote)
                    || !cmd.optString("profile").equals(profile(e.device))))
                throw new IOException("书库已变化，请重新选择原书");
            if (cloud && !"kindle".equals(mode)) {
                changed.accept("cloud");
                try {
                    fetchCloud(e);
                    return "cloud";
                } catch (Exception failure) {
                    check();
                    if ("cloud".equals(mode) || online.apply(e.device)==null) throw failure;
                    changed.accept("fallback");
                }
            } else changed.accept("kindle");
            check();
            DiscoveredDevice live = online.apply(e.device);
            if (live==null || !e.device.equals(live.deviceId)) throw new IOException("请等待 Kindle 上线");
            checkCacheResult(sync.cacheBookFromKindle(live,bound.clientToken,e.id),false);
            return "kindle";
        }
    }

    private void fetchCloud(Entry e) throws Exception {
        JSONObject info = LocalLibraryStore.readJsonObject(outline(e));
        if (!matches(e,info)) throw new IOException("请重新连接 Kindle 更新书架");
        dav = new ShelfDav(config(profile(e.device)));
        File dir = store.bookDir(e.device,e.id);
        if (!dir.isDirectory() && !dir.mkdirs()) throw new IOException("无法创建缓存目录");
        File tmp = File.createTempFile("dav",".part",dir);
        try {
            dav.download(e.remote,info,tmp,progress);
            check();
            if (!info.optString("bodySha256").isEmpty()) {
                File body = File.createTempFile("body", ".part", dir);
                try {
                    TxtReader.normalize(tmp,body,info.getString("bodySha256"));
                    check();
                    install(store,e,info,body);
                } finally { if (body.exists()) body.delete(); }
            } else install(store,e,info,tmp);
        } finally { if (tmp.exists()) tmp.delete(); }
    }

    static void install(LocalLibraryStore store, Entry e, JSONObject info, File tmp) throws Exception {
        JSONObject b = e.book;
        String format = info.getString("format");
        ReadingProgress p = ReadingProgress.fromJson(b.has("readerProgress") ? b.getJSONObject("readerProgress") : info.getJSONObject("progress"));
        long now = System.currentTimeMillis()/1000L;
        synchronized (store) {
            CachedBookMeta old = store.getBookMeta(e.device,e.id);
            if (old!=null && (old.progressDirty || old.annotationsDirty || store.hasDirtyReadingTime(e.device,e.id)))
                throw new IOException("请先同步本书的阅读记录");
            // Re-downloading the original is not a sync. Its outline may predate
            // a successful DAV-only update, even when all dirty flags are clear.
            boolean keep = old != null && (store.dualEnabled(e.device)
                    || DualReaderSync.pending(store,e.device,e.id));
            CachedBookMeta meta = new CachedBookMeta(e.id,b.optString("name"),b.optString("author"),format,info.optBoolean("nativeTxt") ? "body.txt" : e.remote,tmp.length(),"",
                    b.optBoolean("hasCover"),ReaderSyncManager.parseChapters(info.getJSONArray("chapters")),
                    keep ? old.baseProgress : p, keep ? old.localProgress : p, keep ? old.remoteProgress : p,
                    false,false,keep ? old.lastSyncedAt : 0,now,
                    null,0,old==null?0:old.remoteReadingSec,old==null?0:old.lastOpenedAt);
            if (meta.chapters.isEmpty()) throw new IOException("章节信息不完整");
            if (old==null) store.replaceAnnotations(e.device,e.id,ReaderSyncManager.parseAnnotations(info.optJSONArray("annotations")),false);
            store.saveBookMeta(e.device,meta);
            if (!tmp.renameTo(store.getBookFile(e.device,e.id,format))) throw new IOException("保存原书失败");
            store.invalidateLibrary();
        }
        store.ensureLocalCoverFile(e.device,e.id);
    }
}
