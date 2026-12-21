package cn.legadobox.companion.reader;

import java.io.File;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.*;
import org.json.JSONObject;
import static cn.legadobox.companion.reader.NativeReaderData.*;

/** Stable per-account phone counters shared by first connection and ordinary book sync. */
final class PhoneHistory {
    private PhoneHistory() {}

    static String account(JSONObject cfg) throws Exception {
        return id(cfg.optString("url").trim().replaceAll("/+$", "") + "\n" + cfg.optString("user").trim());
    }

    private static File receipt(LocalLibraryStore store, String device) {
        return new File(store.deviceDir(device), "dav-history.json");
    }

    static void reset(LocalLibraryStore store, String device) throws IOException {
        LocalLibraryStore.writeAtomic(receipt(store, device), "{}".getBytes(StandardCharsets.UTF_8));
    }

    // Each bound Kindle has its own local cache of phone seconds. Re-reading
    // a cache never adds it twice, including on retry after a lost PUT reply.
    static Map<String, Map<String, Long>> record(LocalLibraryStore store, String account, String device,
            String client, Map<String, Map<String, Long>> samples) throws Exception {
        File ledger = new File(store.getRootDir(), "phone-time-" + account + ".json");
        synchronized (store) {
            JSONObject doc = LocalLibraryStore.readJsonObject(ledger);
            if (doc == null && ledger.exists()) throw new IOException("手机时长记录异常");
            if (doc == null) doc = new JSONObject();
            JSONObject all = child(doc, client);
            String sourceKey = id(device);
            Map<String, Map<String, Long>> totals = new LinkedHashMap<>();
            boolean changed = false;
            for (Map.Entry<String, Map<String, Long>> item : samples.entrySet()) {
                JSONObject sources = child(all, item.getKey());
                JSONObject mine = child(sources, sourceKey);
                for (Map.Entry<String, Long> e : item.getValue().entrySet()) {
                    if (e.getValue() > mine.optLong(e.getKey())) {
                        mine.put(e.getKey(), e.getValue());
                        changed = true;
                    }
                }
                Map<String, Long> days = new HashMap<>();
                for (String key : keys(sources)) {
                    JSONObject data = sources.getJSONObject(key);
                    for (String day : keys(data)) days.merge(day, data.getLong(day), Math::addExact);
                }
                totals.put(item.getKey(), days);
            }
            if (changed) LocalLibraryStore.writeAtomic(ledger, doc.toString().getBytes(StandardCharsets.UTF_8));
            return totals;
        }
    }

    // Snapshot the time ledger itself, including evicted and already acknowledged
    // books. Never export remoteReadingSec, clear LAN receipts or consume edits.
    static void backfill(LocalLibraryStore store, String device, String client, JSONObject cfg, ReaderDav dav)
            throws Exception {
        String account = account(cfg);
        String key = id(account + "\n" + client);
        File marker = receipt(store, device);
        Map<String, Map<String, Long>> samples = new LinkedHashMap<>();
        Map<String, String> titles = new HashMap<>();
        synchronized (store) {
            JSONObject last = LocalLibraryStore.readJsonObject(marker);
            if (last != null && key.equals(last.optString("completed"))) return;
            File file = new File(store.deviceDir(device), "reading_time.json");
            JSONObject local = LocalLibraryStore.readJsonObject(file);
            if (local == null && file.exists()) throw new IOException("手机时长账本读取失败");
            if (local == null) return;
            for (String book : keys(local)) {
                if (!book.matches("[a-f0-9]{32}")) continue;
                JSONObject days = local.getJSONObject(book).getJSONObject("days");
                Map<String, Long> report = new HashMap<>();
                for (String day : keys(days)) {
                    long value = days.getLong(day);
                    if (value > 0) report.put(day, value);
                }
                if (report.isEmpty()) continue;
                ReaderModels.CachedBookMeta meta = store.getBookMeta(device, book);
                titles.put(book, meta == null ? "" : meta.name);
                samples.put(book, report);
            }
        }
        if (!samples.isEmpty()) {
            Map<String, Map<String, Long>> totals = record(store, account, device, client, samples);
            dav.update(ReaderDav.TIME, doc -> {
                boolean changed = false;
                for (String book : totals.keySet()) {
                    changed |= time(doc, client, book, titles.get(book), totals.get(book));
                }
                return changed;
            });
        }
        LocalLibraryStore.writeAtomic(
                marker, new JSONObject().put("completed", key).toString().getBytes(StandardCharsets.UTF_8));
    }
}
