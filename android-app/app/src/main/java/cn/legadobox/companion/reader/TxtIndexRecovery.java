package cn.legadobox.companion.reader;

import static java.nio.charset.StandardCharsets.UTF_8;

import cn.legadobox.companion.reader.ReaderModels.*;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.RandomAccessFile;
import java.security.MessageDigest;
import java.util.ArrayList;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONObject;

/** A phone part number is never a Kindle chapter number. Only switch after checking
 * the exact book, the byte ranges and every pending local anchor. */
final class TxtIndexRecovery {
    static final class IndexProblem extends IOException {
        IndexProblem(String message) { super(message); }
    }
    static final String NO_INDEX = "缺少 Kindle TXT 目录，已保留手机记录，请连接 Kindle 更新目录";
    static final String DIFFERENT = "TXT 正文或目录已变化，已保留记录，请重新缓存本书";
    private static final String UNSAFE = "无法唯一定位 TXT 阅读记录，已保留原缓存，未写入 Kindle";

    static boolean missing(CachedBookMeta meta) {
        return meta != null && "txt".equalsIgnoreCase(meta.format) && meta.chapters.isEmpty();
    }

    static boolean same(List<ChapterEntry> local, List<ChapterEntry> incoming) {
        if (local.size() != incoming.size()) return false;
        for (int i = 0; i < local.size(); i++) {
            ChapterEntry a = local.get(i), b = incoming.get(i);
            if (a.start != b.start || a.end != b.end || a.index != b.index
                    || (a.start < 0 && !a.title.equals(b.title))) return false;
        }
        return true;
    }

    static boolean changed(CachedBookMeta meta, JSONObject bundle) {
        if (meta == null || !"txt".equalsIgnoreCase(meta.format)) return false;
        if (bundle == null || !bundle.has("chapters")) return missing(meta);
        return !same(meta.chapters, ReaderSyncManager.parseChapters(bundle.optJSONArray("chapters")));
    }

    // Older LAN peers can omit the directory field entirely. Keep annotation-only
    // sync for a single part when every mark already has the peer's full key.
    // Never turn a guessed part number into a remote position or bookmark.
    static boolean legacyMarksOnly(LocalLibraryStore.SyncSnapshot snapshot, JSONObject bundle) {
        CachedBookMeta meta = snapshot.meta;
        if (!missing(meta) || bundle.has("chapters") || bundle.has("readerRevision")
                || meta.progressDirty || meta.fileSize <= 0 || TxtReader.partCount(meta.fileSize) != 1
                || meta.fileSize != bundle.optLong("fileSize") || meta.fileEtag.isEmpty()
                || !meta.fileEtag.equals(bundle.optString("fileEtag"))) return false;
        ReadingProgress remote = ReadingProgress.fromJson(bundle.optJSONObject("progress"));
        String key = remote.chapter;
        if (!key.startsWith("local://") || !key.endsWith("/0") || remote.chapterIndex != 0
                || !key.equals(meta.baseProgress.chapter) || !remote.samePosition(meta.baseProgress)) return false;
        if (snapshot.annotations != null) {
            for (ReaderAnnotation a : snapshot.annotations) {
                if (!key.equals(a.chapter) || "bookmark".equals(a.kind)) return false;
            }
        }
        for (ReaderAnnotation a : ReaderSyncManager.parseAnnotations(bundle.optJSONArray("annotations")))
            if (!key.equals(a.chapter)) return false;
        return true;
    }

    // Called before *either* transport merges or sends anything. A cached, indexed
    // book can still use DAV offline. A virtual part list cannot.
    static boolean reconcile(LocalLibraryStore store, String device, CachedBookMeta meta,
                             JSONObject bundle) throws Exception {
        if (!missing(meta) && !changed(meta, bundle)) return false;
        if (bundle == null || bundle.optJSONArray("chapters") == null
                || bundle.getJSONArray("chapters").length() == 0) throw new IOException(NO_INDEX);
        if (!missing(meta)) throw new IOException(DIFFERENT);
        if (!meta.fileEtag.isEmpty() && meta.fileEtag.equals(bundle.optString("fileEtag"))
                && meta.fileName.equals(bundle.optString("fileName"))) {
            recover(store, device, meta, bundle, null);
            return true;
        }
        // The shelf may already have the native body digest for an older CRLF/GBK
        // original. Reuse it only when the current Kindle reports the same edition.
        JSONObject book = bundle.getJSONObject("book");
        File outlines = new File(store.deviceDir(device), "outlines");
        JSONObject info = LocalLibraryStore.readJsonObject(new File(outlines,
                LocalLibraryStore.safeSegment(meta.bookId) + ".json"));
        if (!"body.txt".equals(bundle.optString("fileName")) || info == null
                || info.optString("bodySha256").isEmpty() || bundle.optString("fileEtag").isEmpty()
                // readerVersion ends in the body.txt ETag. The bundle only carries the latter.
                || !info.optString("version").endsWith("body.txt" + bundle.optString("fileEtag"))
                || !info.optString("bookUrl").equals(book.optString("bookUrl"))
                || !same(ReaderSyncManager.parseChapters(info.optJSONArray("chapters")),
                         ReaderSyncManager.parseChapters(bundle.optJSONArray("chapters"))))
            throw new IOException(DIFFERENT);
        File original = store.getBookFile(device, meta.bookId, meta.format);
        File body = File.createTempFile("recovered", ".part", original.getParentFile());
        try {
            TxtReader.normalize(original, body, info.getString("bodySha256"));
            recover(store, device, meta, bundle, body, true);
        } finally { body.delete(); }
        return true;
    }

    // A re-cache may replace the old original with Kindle's UTF-8/LF body. Never
    // change the live file until the staged bytes are verified against the original.
    static CachedBookMeta recover(LocalLibraryStore store, String device, CachedBookMeta old,
                                  JSONObject bundle, File staged) throws Exception {
        return recover(store, device, old, bundle, staged, false);
    }

    private static CachedBookMeta recover(LocalLibraryStore store, String device, CachedBookMeta old,
                                          JSONObject bundle, File staged, boolean normalized) throws Exception {
        File file = store.getBookFile(device, old.bookId, "txt");
        File body = staged == null ? file : staged;
        String name = bundle.optString("fileName");
        boolean nativeTxt = "body.txt".equals(name);
        JSONObject book = bundle.getJSONObject("book");
        String url = book.optString("bookUrl");
        if (!"txt".equals(bundle.optString("format")) || !old.bookId.equals(book.optString("id"))
                || !url.startsWith("local://") || !old.baseProgress.chapter.startsWith(url + "/")
                || !file.isFile() || file.length() != old.fileSize || body.length() != bundle.optLong("fileSize")
                || body.length() == 0) throw new IOException(DIFFERENT);
        List<ChapterEntry> chapters = ReaderSyncManager.parseChapters(bundle.optJSONArray("chapters"));
        if (chapters.isEmpty()) throw new IOException(NO_INDEX);
        long end = 0;
        for (int i = 0; i < chapters.size(); i++) {
            ChapterEntry c = chapters.get(i);
            if (c.index != i || c.start < end) throw new IOException(DIFFERENT);
            end = c.end;
            // Legacy indexes may omit end, just as in TxtReader.read().
            if (!nativeTxt && end < 0)
                end = i + 1 < chapters.size() ? chapters.get(i + 1).start : body.length();
            if (end <= c.start || end > body.length() || end - c.start > 2 * 1024 * 1024)
                throw new IOException(DIFFERENT);
        }
        if (staged != null && !normalized) {
            String hash = digest(staged);
            if (!hash.equals(digest(file))) {
                if (!nativeTxt) throw new IOException(DIFFERENT);
                File check = File.createTempFile("txt-verify", ".part", file.getParentFile());
                try {
                    TxtReader.normalize(file, check, hash);
                    normalized = true;
                } finally { check.delete(); }
            }
        }
        ReadingProgress remote = ReadingProgress.fromJson(bundle.getJSONObject("progress"));
        if (remote.chapterIndex >= chapters.size() || !remote.chapter.equals(url + "/" + remote.chapterIndex))
            throw new IOException(DIFFERENT);
        List<ReaderAnnotation> original = store.getAnnotations(device, old.bookId);
        List<ReaderAnnotation> marks = new ArrayList<>();
        ReadingProgress local = remote;
        boolean keep = old.progressDirty || old.localProgress.localOnly;
        try (RandomAccessFile src = new RandomAccessFile(file, "r");
             RandomAccessFile dst = new RandomAccessFile(body, "r")) {
            TxtReader from = new TxtReader(src, old.chapters);
            TxtReader to = new TxtReader(dst, chapters);
            if (keep) {
                ReadingProgress p = old.localProgress;
                if (p.chapterIndex >= from.count()) throw new IOException(UNSAFE);
                String context = p.context.trim();
                if (context.isEmpty() && p.offset == 0 && p.chapterIndex == 0) {
                    local = new ReadingProgress(url + "/0", 0, 0, "", p.finished, p.updatedAt, p.localOnly);
                } else {
                    Anchor a = locate(from, to, p.chapterIndex, context, nativeTxt, true, !normalized);
                    local = new ReadingProgress(url + "/" + a.index, a.index, a.start, a.context,
                            p.finished, p.updatedAt, p.localOnly);
                }
            }
            for (ReaderAnnotation mark : original) {
                if (!mark.pending) {
                    marks.add(mark);
                    continue;
                }
                if (mark.chapter.contains("/") && !mark.chapter.startsWith(url + "/")) throw new IOException(UNSAFE);
                int index = Integer.parseInt(mark.chapter.substring(mark.chapter.lastIndexOf('/') + 1));
                boolean point = "bookmark".equals(mark.kind);
                String quote = mark.quote.isEmpty() ? mark.after : mark.quote;
                Anchor a = locate(from, to, index, quote, nativeTxt, point, !normalized);
                JSONObject updated = mark.toJson().put("chapter", url + "/" + a.index)
                        .put("start", a.start).put("end", point ? a.start : a.start + NativeReaderData.bytes(quote))
                        .put("document", a.document).put("pending", true);
                if (point) updated.put("quote", a.context).put("before", a.before).put("after", a.after)
                        .put("uniqueQuote", a.unique);
                ReaderAnnotation migrated = ReaderAnnotation.fromJson(updated);
                NativeReaderData.checkMark(migrated);
                marks.add(migrated);
            }
        }
        long now = System.currentTimeMillis()/1000L;
        CachedBookMeta next = new CachedBookMeta(old.bookId, LocalLibraryStore.resolveBookName(book, old.name), LocalLibraryStore.resolveBookAuthor(book, old.author), old.format, name,
                body.length(), bundle.optString("fileEtag"), old.hasCover, chapters,
                keep ? old.baseProgress : remote, local, remote, keep, old.annotationsDirty,
                old.lastSyncedAt, Math.max(now, old.cachedAt + 1), null, 0, old.remoteReadingSec, old.lastOpenedAt);
        store.installTxtIndex(device, old, original, next, marks, staged);
        return next;
    }

    private static final class Anchor {
        int index, start;
        String context, document, before, after;
        boolean unique;
    }

    private static String compact(String s) {
        return s.replaceAll("[\\s　]+", "");
    }

    private static Anchor locate(TxtReader from, TxtReader to, int index, String quote,
                                 boolean nativeTxt, boolean point, boolean sameBytes) throws IOException {
        String needle = compact(quote);
        if (needle.isEmpty() || index < 0 || index >= from.count()) throw new IOException(UNSAFE);
        String source = compact(from.read(index));
        int pos = source.indexOf(needle);
        if (pos < 0 || pos != source.lastIndexOf(needle)) throw new IOException(UNSAFE);
        Anchor result = null;
        for (int i = 0; i < to.count(); i++) {
            if (Thread.currentThread().isInterrupted()) throw new IOException("已取消目录更新");
            if (sameBytes && !from.overlaps(index, to, i)) continue;
            String raw = to.read(i);
            String text = nativeTxt ? raw : ReaderAnchors.paragraphs(LocalBookEngine.txtToParagraphHtml(raw), false);
            String stripped = compact(text);
            int at = stripped.indexOf(needle);
            if (at < 0) continue;
            if (result != null || at != stripped.lastIndexOf(needle)) throw new IOException(UNSAFE);
            int start = 0;
            while (start < text.length()) {
                char ch = text.charAt(start);
                if (ch != ' ' && ch != '　' && !(ch >= '\t' && ch <= '\r') && at-- == 0) break;
                start++;
            }
            if (start >= text.length() || (!point && !text.startsWith(quote, start))) throw new IOException(UNSAFE);
            Anchor a = new Anchor();
            a.index = i;
            a.start = NativeReaderData.bytes(text.substring(0, start));
            a.context = NativeReaderData.fit(text.substring(start), 96, false);
            a.document = nativeTxt ? ReaderAnchors.fingerprint(text.getBytes(UTF_8)) : "";
            a.before = NativeReaderData.fit(text.substring(0, start), 48, true);
            a.after = NativeReaderData.fit(text.substring(start + a.context.length()), 48, false);
            a.unique = text.indexOf(a.context) == text.lastIndexOf(a.context);
            result = a;
        }
        if (result == null) throw new IOException(UNSAFE);
        return result;
    }

    private static String digest(File file) throws Exception {
        MessageDigest hash = MessageDigest.getInstance("SHA-256");
        try (FileInputStream in = new FileInputStream(file)) {
            byte[] buf = new byte[32768];
            for (int n; (n = in.read(buf)) > 0;) hash.update(buf, 0, n);
        }
        StringBuilder result = new StringBuilder();
        for (byte b : hash.digest()) result.append(String.format("%02x", b & 255));
        return result.toString();
    }
}
