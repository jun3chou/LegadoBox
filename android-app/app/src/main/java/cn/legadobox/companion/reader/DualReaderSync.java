package cn.legadobox.companion.reader;

import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.reader.ReaderModels.*;
import java.io.*;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.*;
import org.json.*;
import static cn.legadobox.companion.reader.NativeReaderData.*;

/**
 * One synchronization attempt under the existing device/book lock. Network I/O
 * never holds the library monitor. LAN and DAV acknowledge different versions.
 */
final class DualReaderSync {
    interface Lan {
        JSONObject request(DiscoveredDevice dev, String token, String path, JSONObject body) throws IOException;
    }
    private final Lan lan;
    private final LocalLibraryStore store;
    private final String device, book, client, clientName, choice, account;
    private final ReaderDav dav;
    private final File file;
    private JSONObject state, bundle;
    private CachedBookMeta meta;
    private List<ReaderAnnotation> annotations;
    private Map<String, Long> seconds;
    private String url;
    private ReaderMerge positions, notes;
    private ReaderAnchors anchors;
    private boolean cloudPosition, cloudNotes, cloudTime, lanOK, previousPending, cloudConnFailed;
    private boolean notesUsable = true;
    private long cloudTotal;
    private String problem = "";

    DualReaderSync(Lan lan, LocalLibraryStore store, String device, String book, String client, String name,
            String choice, JSONObject config, ReaderDav dav) throws Exception {
        this.lan = lan;
        this.store = store;
        this.device = device;
        this.book = book;
        this.client = client;
        this.clientName = name;
        this.choice = choice;
        this.dav = dav;
        file = new File(store.bookDir(device, book), "dual.json");
        account = PhoneHistory.account(config);
    }

    static boolean pending(LocalLibraryStore store, String device, String book) {
        File f = new File(store.bookDir(device, book), "dual.json");
        if (!f.isFile()) return false;
        JSONObject state = LocalLibraryStore.readJsonObject(f);
        return state == null || state.optBoolean("pending");
    }

    static boolean needsCloud(LocalLibraryStore store, String device, String book) {
        JSONObject state = LocalLibraryStore.readJsonObject(new File(store.bookDir(device, book), "dual.json"));
        return state != null && state.optBoolean("retryCloud");
    }

    private void persist() throws Exception {
        LocalLibraryStore.writeAtomic(file, state.toString().getBytes(StandardCharsets.UTF_8));
    }

    private String binding() throws Exception {
        String chapter = meta.baseProgress.chapter;
        String bound = chapter.startsWith("local://") ? chapter.substring(0, chapter.lastIndexOf('/')) : "";
        JSONObject shelf = LocalLibraryStore.readJsonObject(store.shelfFile(device));
        JSONArray items = shelf == null ? null : shelf.optJSONArray("items");
        for (int i = 0; items != null && i < items.length(); i++) {
            JSONObject b = items.getJSONObject(i);
            if (!book.equals(b.optString("id"))) continue;
            if (!bound.isEmpty() && !bound.equals(b.optString("bookUrl"))) throw new IOException("书籍已换源");
            bound = b.optString("bookUrl");
            break;
        }
        if (!bound.matches("local://[a-f0-9]{64}") || !book.matches("[a-f0-9]{32}"))
            throw new IOException("请重新连接 Kindle 核对版本");
        return bound;
    }

    private void snapshot() throws Exception {
        synchronized (store) {
            meta = store.getBookMeta(device, book);
            if (meta == null) throw new IOException("缓存缺失");
            annotations = store.getAnnotations(device, book);
            seconds = store.getBookReadingTime(device, book);
            url = binding();
            state = LocalLibraryStore.readJsonObject(file);
            if (state == null && file.exists()) throw new IOException("同步记录异常");
            if (state == null || !account.equals(state.optString("account")))
                state = new JSONObject().put("account", account);
            if (!url.equals(state.optString("binding", url))) throw new IOException("版本已变化");
            previousPending = state.optBoolean("pending");
            state.put("binding", url).put("pending", true).put("retryCloud", true);
            persist();
        }
    }

    private ReaderMerge plan(String part) throws Exception {
        return new ReaderMerge(child(state, part), choice, url, meta, annotations, bundle, anchors);
    }

    private void report(String stage, Exception e) {
        // Report the first failed document. Other documents have independent
        // receipts and can still be safely merged when the binding is verified.
        if (ReaderDav.isConnectionFailure(e)) cloudConnFailed = true;
        if (problem.isEmpty()) problem = "WebDAV " + stage + " · " + ReaderDav.reason(e);
    }

    private void fallbackNotes() throws Exception {
        notes = plan("notes");
        if (bundle == null) return;
        try {
            notes.notes(null);
        } catch (Exception invalidAnnotations) {
            // Don't submit a partially built patch or replace the phone's annotations.
            notes = plan("notes");
            notesUsable = false;
            report("标注", invalidAnnotations);
        }
    }

    private void cloud() throws Exception {
        try {
            dav.update(ReaderDav.LIBRARY, doc -> {
                positions = plan("progress");
                positions.positions(doc);
                return positions.changed;
            });
            cloudPosition = true;
        } catch (Exception e) {
            report("进度", e);
            boolean verified = positions != null && positions.bindingVerified;
            if (positions != null && !verified && !(e instanceof ReaderDav.HttpFailure))
                problem = "云端原书未匹配，已暂停写入";
            positions = plan("progress");
            if (bundle != null) positions.positions(null);
            // Never create orphan marks or time records for an unverified edition.
            if (!verified) {
                fallbackNotes();
                return;
            }
        }
        try {
            dav.update(ReaderDav.NOTES, doc -> {
                notes = plan("notes");
                notes.notes(doc);
                return notes.changed;
            });
            cloudNotes = true;
        } catch (Exception e) {
            report("标注", e);
            fallbackNotes();
        }
        try {
            Map<String, Long> cumulative = PhoneHistory.record(store, account, device, client,
                    Collections.singletonMap(book,seconds)).get(book);
            dav.update(ReaderDav.TIME, doc -> {
                boolean changed = time(doc, client, book, meta.name, cumulative);
                long total = 0;
                for (String key : keys(doc)) {
                    JSONObject peer = doc.optJSONObject(key);
                    JSONObject books = peer == null ? null : peer.optJSONObject("books");
                    JSONObject entry = books == null ? null : books.optJSONObject(book);
                    if (entry != null) total = Math.addExact(total, Math.max(0, entry.optLong("seconds")));
                }
                cloudTotal = total;
                return changed;
            });
            cloudTime = true;
        } catch (Exception e) {
            report("时长", e);
        }
    }

    // Only known responses describe a revision mismatch. A timeout can also
    // mean that the device committed the write but its reply never arrived.
    static final class LanFailure extends IOException {
        LanFailure(int code, String error) {
            super(description(code, error));
        }

        private static String description(int code, String error) {
            if (code == 401) return "Kindle 需要重新验证";
            if (code == 409) {
                if ("阅读记录已变化，请重新同步".equals(error)) return "Kindle 记录已变化，请重新同步";
                if ("开源阅读正在保存，请稍后重试".equals(error) || error.startsWith("后台正忙"))
                    return "Kindle 待同步";
            }
            return "Kindle 写入未确认";
        }
    }

    private void sendLan(DiscoveredDevice dev, String token) throws Exception {
        if (bundle == null) return;
        JSONObject times = new JSONObject(seconds);
        boolean sendTime = !canonical(times).equals(state.optString("lanTime", "{}"));
        if (positions.push || notes.send.length() > 0 || sendTime) {
            JSONObject payload = new JSONObject()
                                         .put("dual", true)
                                         .put("readerRevision", bundle.getString("readerRevision"))
                                         .put("clientId", client)
                                         .put("clientName", clientName)
                                         .put("bookId", book)
                                         .put("applyProgress", positions.push)
                                         .put("annotations", notes.send);
            if (positions.push) payload.put("progress", positions.target.toJson());
            if (sendTime) payload.put("readingTime", times);
            JSONObject reply = lan.request(dev, token, "/api/reader/sync", payload);
            if (positions.push) {
                ReadingProgress normalized = ReadingProgress.fromJson(reply.getJSONObject("progress"));
                child(positions.receipts, "position")
                        .put("normalized", ReaderMerge.location(normalized))
                        .put("sentPosition", positions.target.toJson());
            }
            state.put("lanTime", canonical(times));
        }
        lanOK = true;
    }

    private void commit(ReaderMerge result, String part, boolean cloudOK) throws Exception {
        if (!cloudOK && !lanOK) return;
        state.put(part, result.receipts);
    }

    SyncResult run(DiscoveredDevice dev, String token) throws Exception {
        snapshot();
        anchors = new ReaderAnchors(store, device, meta);
        if (dev != null && dev.ip != null && !dev.ip.isEmpty()) {
            try {
                JSONObject data = lan.request(
                        dev, token, "/api/reader/bundle?dual=1&id=" + URLEncoder.encode(book, "UTF-8"), null);
                if (!url.equals(data.getJSONObject("book").optString("bookUrl"))
                        || data.optString("readerRevision").isEmpty())
                    throw new IOException("Kindle 不匹配");
                bundle = data;
            } catch (IOException ignored) { /* DAV remains available. */
            }
        }
        try {
            if (state.optBoolean("txtIndexMismatch") && (bundle == null || !bundle.has("chapters")))
                throw new IOException(TxtIndexRecovery.DIFFERENT);
            if (TxtIndexRecovery.reconcile(store, device, meta, bundle)) {
                snapshot();
                anchors = new ReaderAnchors(store, device, meta);
            }
            state.remove("txtIndexMismatch");
        } catch (Exception e) {
            if (bundle != null) {
                state.put("txtIndexMismatch", true);
                persist();
            }
            throw new TxtIndexRecovery.IndexProblem(e instanceof IOException ? e.getMessage() : TxtIndexRecovery.DIFFERENT);
        }
        cloud();
        String lanProblem = "";
        try {
            sendLan(dev, token);
        } catch (IOException e) {
            lanProblem = e instanceof LanFailure ? e.getMessage() : "Kindle 待同步";
        }
        // Keep the snapshot guard even if DAV succeeded. A rejected LAN write
        // must never advance its receipts or replace newer local edits.
        boolean stale = bundle != null && !lanOK;
        boolean complete = cloudPosition && cloudNotes && cloudTime;
        JSONObject conflict = positions.conflict != null ? positions.conflict : notes.conflict;
        boolean changed = meta.progressDirty || meta.annotationsDirty
                || !positions.target.samePosition(meta.localProgress)
                || (cloudNotes && !sameNotes(annotations, notes.merged))
                || store.hasDirtyReadingTime(device, book);
        boolean pending = conflict != null || !complete || stale || (!lanOK && (previousPending || changed));
        boolean raced = false;
        synchronized (store) {
            CachedBookMeta latest = store.getBookMeta(device, book);
            if (latest == null || latest.cachedAt != meta.cachedAt) throw new IOException("缓存已变化");
            if (notesUsable && !stale && (lanOK || cloudNotes)) {
                if (sameNotes(annotations, store.getAnnotations(device, book))) {
                    if (!sameNotes(annotations, notes.merged) || latest.annotationsDirty)
                        store.replaceAnnotations(device, book, notes.merged, notes.conflict != null);
                    commit(notes, "notes", cloudNotes);
                } else {
                    // The submitted version, not subsequent edits, was acknowledged.
                    if (notes.conflict == null) commit(notes, "notes", cloudNotes);
                    raced = true;
                }
            }
            latest = store.getBookMeta(device, book);
            JSONObject updated = latest.toJson();
            if (!stale && (lanOK || cloudPosition) && positions.conflict == null
                    && !meta.localProgress.localOnly) {
                ReadingProgress p = positions.target;
                if (canonical(latest.localProgress.toJson()).equals(canonical(meta.localProgress.toJson()))) {
                    if (!p.samePosition(anchors.position(latest.localProgress)))
                        store.rememberBeforeSync(device, latest, p);
                    updated.put("localProgress", p.toJson())
                            .put("baseProgress", p.toJson())
                            .put("remoteProgress", p.toJson())
                            .put("progressDirty", false)
                            .put("lastSyncedAt", System.currentTimeMillis() / 1000);
                    if (!latest.localProgress.samePosition(p)) {
                        updated.put("baseShelfAt", System.currentTimeMillis()).put("baseShelfPct", -1);
                    }
                    commit(positions, "progress", cloudPosition);
                } else {
                    commit(positions, "progress", cloudPosition);
                    raced = true;
                }
            }
            if (cloudTime) {
                updated.put("remoteReadingSec", cloudTotal);
                if (store.hasDirtyReadingTime(device, book)) store.acknowledgeSeconds(device, book, seconds, 0);
            }
            store.saveBookMeta(device, CachedBookMeta.fromJson(updated));
            state.put("pending", pending || raced).put("retryCloud", !complete || raced || conflict != null);
            persist();
        }
        String message = conflict != null   ? "有冲突，请在阅读页选择版本"
                : !problem.isEmpty()        ? (lanOK ? "已同步到 Kindle，" : "") + problem
                : stale && complete         ? "已同步到 WebDAV，" + lanProblem
                : raced                     ? "新修改待同步"
                : complete                  ? (lanOK ? "已同步到 Kindle 和 WebDAV" : "已同步到 WebDAV")
                : lanOK                     ? "已同步到 Kindle，WebDAV 待重试"
                                            : "WebDAV 同步未完成，记录已保留";
        SyncResult r = new SyncResult((complete || lanOK) && conflict == null,
                lanOK && bundle.optBoolean("legadoRunning"), false, null, message, 0);
        r.dual = true;
        r.lanConnected = lanOK;
        r.lanPending = stale;
        r.davComplete = complete;
        r.dualConflict = conflict;
        r.pending = raced || stale;
        r.partial = !complete || stale;
        r.cloudConnectionFailed = cloudConnFailed;
        return r;
    }

    private static boolean sameNotes(List<ReaderAnnotation> a, List<ReaderAnnotation> b) throws Exception {
        if (a.size() != b.size()) return false;
        for (int i = 0; i < a.size(); i++)
            if (!canonical(a.get(i).toJson()).equals(canonical(b.get(i).toJson()))) return false;
        return true;
    }
}
