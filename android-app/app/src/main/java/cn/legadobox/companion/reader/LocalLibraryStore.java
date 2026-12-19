package cn.legadobox.companion.reader;

import android.content.Context;
import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.CachedFont;
import cn.legadobox.companion.reader.ReaderModels.ReaderAnnotation;
import cn.legadobox.companion.reader.ReaderModels.ReaderSettings;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Date;
import java.util.HashMap;
import java.util.Iterator;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.json.JSONArray;
import org.json.JSONObject;

public final class LocalLibraryStore {
    private final File rootDir;

    public LocalLibraryStore(Context context) {
        this(new File(context.getFilesDir(), "reader_library"));
    }

    public LocalLibraryStore(File rootDir) {
        this.rootDir = rootDir;
    }

    public File getRootDir() {
        return rootDir;
    }

    public static String safeSegment(String raw) {
        if (raw == null || raw.trim().isEmpty()) return "default";
        String clean = raw.trim().replaceAll("[^a-zA-Z0-9._-]", "_");
        if (clean.isEmpty() || ".".equals(clean) || "..".equals(clean)) return "default";
        if (clean.length() <= 64) return clean;
        return clean.substring(0, 32) + "_" + sha1Short(raw);
    }

    private static String sha1Short(String input) {
        try {
            MessageDigest md = MessageDigest.getInstance("SHA-1");
            byte[] d = md.digest(input.getBytes(StandardCharsets.UTF_8));
            StringBuilder sb = new StringBuilder();
            for (int i = 0; i < 6 && i < d.length; i++) {
                sb.append(String.format(Locale.US, "%02x", d[i] & 0xff));
            }
            return sb.toString();
        } catch (Exception e) {
            return String.valueOf(Math.abs(input.hashCode()));
        }
    }

    public File deviceDir(String deviceId) {
        return new File(new File(rootDir, "devices"), safeSegment(deviceId));
    }

    public File bookDir(String deviceId, String bookId) {
        return new File(new File(deviceDir(deviceId), "books"), safeSegment(bookId));
    }

    public File getBookFile(String deviceId, String bookId, String format) {
        File dir = bookDir(deviceId, bookId);
        if ("epub".equalsIgnoreCase(format)) return new File(dir, "book.epub");
        return new File(dir, "original.txt");
    }

    public File getBookFileIfPresent(String deviceId, String bookId) {
        CachedBookMeta meta = getBookMeta(deviceId, bookId);
        if (meta != null) {
            File f = getBookFile(deviceId, bookId, meta.format);
            if (f.isFile() && f.length() > 0) return f;
        }
        File epub = new File(bookDir(deviceId, bookId), "book.epub");
        if (epub.isFile() && epub.length() > 0) return epub;
        File txt = new File(bookDir(deviceId, bookId), "original.txt");
        if (txt.isFile() && txt.length() > 0) return txt;
        return null;
    }

    public File fontsDir() {
        return new File(rootDir, "fonts");
    }

    public File getFontFile(String fileName) {
        if (fileName == null || fileName.trim().isEmpty()) return null;
        String safe = new File(fileName.trim()).getName();
        if (!safe.equals(fileName.trim()) || safe.contains("..")) return null;
        File f = new File(fontsDir(), safe);
        return f.isFile() ? f : null;
    }

    public synchronized List<CachedFont> listCachedFonts() {
        List<CachedFont> out = new ArrayList<>();
        File indexFile = new File(fontsDir(), "index.json");
        JSONArray arr = readJsonArray(indexFile);
        if (arr != null) {
            for (int i = 0; i < arr.length(); i++) {
                CachedFont cf = CachedFont.fromJson(arr.optJSONObject(i));
                if (cf != null && !cf.name.isEmpty()) {
                    boolean exists = getFontFile(cf.name) != null;
                    out.add(new CachedFont(cf.name, cf.displayName, cf.size, cf.modTime, exists));
                }
            }
        }
        return out;
    }

    public synchronized void saveFontIndex(List<CachedFont> fonts) {
        try {
            JSONArray arr = new JSONArray();
            for (CachedFont f : fonts) {
                arr.put(f.toJson());
            }
            writeAtomic(new File(fontsDir(), "index.json"), arr.toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
        }
    }

    public synchronized ReaderSettings getSettings() {
        JSONObject obj = readJsonObject(new File(rootDir, "reader_settings.json"));
        return ReaderSettings.fromJson(obj);
    }

    public synchronized void saveSettings(ReaderSettings settings) {
        if (settings == null) return;
        try {
            writeAtomic(new File(rootDir, "reader_settings.json"), settings.toJson().toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
        }
    }

    public synchronized CachedBookMeta getBookMeta(String deviceId, String bookId) {
        File metaFile = new File(bookDir(deviceId, bookId), "meta.json");
        JSONObject obj = readJsonObject(metaFile);
        return CachedBookMeta.fromJson(obj);
    }

    public synchronized void saveBookMeta(String deviceId, CachedBookMeta meta) {
        if (meta == null) return;
        try {
            File metaFile = new File(bookDir(deviceId, meta.bookId), "meta.json");
            writeAtomic(metaFile, meta.toJson().toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
        }
    }

    public synchronized List<CachedBookMeta> listCachedBooks(String deviceId) {
        List<CachedBookMeta> out = new ArrayList<>();
        File booksRoot = new File(deviceDir(deviceId), "books");
        File[] dirs = booksRoot.listFiles();
        if (dirs == null) return out;
        for (File d : dirs) {
            if (!d.isDirectory()) continue;
            CachedBookMeta meta = CachedBookMeta.fromJson(readJsonObject(new File(d, "meta.json")));
            if (meta != null && !meta.bookId.isEmpty() && getBookFileIfPresent(deviceId, meta.bookId) != null) {
                out.add(meta);
            }
        }
        return out;
    }

    public synchronized void saveLocalProgress(String deviceId, String bookId, ReadingProgress progress) {
        CachedBookMeta meta = getBookMeta(deviceId, bookId);
        if (meta == null || progress == null) return;
        CachedBookMeta updated = new CachedBookMeta(
                meta.bookId, meta.name, meta.author, meta.format, meta.fileName,
                meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                meta.baseProgress, progress, meta.remoteProgress,
                true, meta.annotationsDirty, meta.lastSyncedAt, meta.cachedAt
        );
        saveBookMeta(deviceId, updated);
    }

    public synchronized List<ReaderAnnotation> getAnnotations(String deviceId, String bookId) {
        File f = new File(bookDir(deviceId, bookId), "annotations.json");
        JSONArray arr = readJsonArray(f);
        List<ReaderAnnotation> out = new ArrayList<>();
        if (arr != null) {
            for (int i = 0; i < arr.length(); i++) {
                ReaderAnnotation a = ReaderAnnotation.fromJson(arr.optJSONObject(i));
                if (a != null) out.add(a);
            }
        }
        return out;
    }

    public synchronized void replaceAnnotations(String deviceId, String bookId, List<ReaderAnnotation> list, boolean markDirty) {
        try {
            JSONArray arr = new JSONArray();
            if (list != null) {
                for (ReaderAnnotation a : list) arr.put(a.toJson());
            }
            writeAtomic(new File(bookDir(deviceId, bookId), "annotations.json"), arr.toString().getBytes(StandardCharsets.UTF_8));
            CachedBookMeta meta = getBookMeta(deviceId, bookId);
            if (meta != null && meta.annotationsDirty != markDirty) {
                saveBookMeta(deviceId, new CachedBookMeta(
                        meta.bookId, meta.name, meta.author, meta.format, meta.fileName,
                        meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                        meta.baseProgress, meta.localProgress, meta.remoteProgress,
                        meta.progressDirty, markDirty, meta.lastSyncedAt, meta.cachedAt
                ));
            }
        } catch (Exception ignored) {
        }
    }

    public synchronized List<ReaderAnnotation> upsertAnnotation(String deviceId, String bookId, ReaderAnnotation ann) {
        List<ReaderAnnotation> list = getAnnotations(deviceId, bookId);
        boolean replaced = false;
        for (int i = 0; i < list.size(); i++) {
            if (list.get(i).id.equals(ann.id)) {
                list.set(i, ann);
                replaced = true;
                break;
            }
        }
        if (!replaced) list.add(ann);
        replaceAnnotations(deviceId, bookId, list, true);
        return list;
    }

    public synchronized List<ReaderAnnotation> deleteAnnotation(String deviceId, String bookId, String annId) {
        List<ReaderAnnotation> list = getAnnotations(deviceId, bookId);
        long now = System.currentTimeMillis() / 1000L;
        for (int i = 0; i < list.size(); i++) {
            ReaderAnnotation cur = list.get(i);
            if (cur.id.equals(annId)) {
                list.set(i, new ReaderAnnotation(cur.id, cur.kind, cur.chapter, cur.quote, cur.note, cur.start, cur.end, now, true));
                break;
            }
        }
        replaceAnnotations(deviceId, bookId, list, true);
        return list;
    }

    public synchronized void addReadingSeconds(String deviceId, String bookId, int seconds) {
        if (seconds <= 0 || bookId == null || bookId.trim().isEmpty()) return;
        File f = new File(deviceDir(deviceId), "reading_time.json");
        JSONObject root = readJsonObject(f);
        if (root == null) root = new JSONObject();
        String day = new SimpleDateFormat("yyyyMMdd", Locale.US).format(new Date());
        try {
            JSONObject bookObj = root.optJSONObject(bookId);
            if (bookObj == null) {
                bookObj = new JSONObject();
                root.put(bookId, bookObj);
            }
            JSONObject days = bookObj.optJSONObject("days");
            if (days == null) {
                days = new JSONObject();
                bookObj.put("days", days);
            }
            long cur = days.optLong(day, 0);
            days.put(day, cur + seconds);
            bookObj.put("dirty", true);
            writeAtomic(f, root.toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
        }
    }

    public synchronized Map<String, Long> getBookReadingTime(String deviceId, String bookId) {
        Map<String, Long> out = new HashMap<>();
        File f = new File(deviceDir(deviceId), "reading_time.json");
        JSONObject root = readJsonObject(f);
        if (root == null) return out;
        JSONObject bookObj = root.optJSONObject(bookId);
        if (bookObj == null) return out;
        JSONObject days = bookObj.optJSONObject("days");
        if (days == null) return out;
        Iterator<String> keys = days.keys();
        while (keys.hasNext()) {
            String k = keys.next();
            long v = days.optLong(k, 0);
            if (v > 0) out.put(k, v);
        }
        return out;
    }

    public synchronized boolean hasDirtyReadingTime(String deviceId, String bookId) {
        File f = new File(deviceDir(deviceId), "reading_time.json");
        JSONObject root = readJsonObject(f);
        if (root == null) return false;
        JSONObject bookObj = root.optJSONObject(bookId);
        return bookObj != null && bookObj.optBoolean("dirty", false);
    }

    public synchronized void clearReadingTimeDirty(String deviceId, String bookId) {
        File f = new File(deviceDir(deviceId), "reading_time.json");
        JSONObject root = readJsonObject(f);
        if (root == null) return;
        JSONObject bookObj = root.optJSONObject(bookId);
        if (bookObj == null) return;
        try {
            bookObj.put("dirty", false);
            writeAtomic(f, root.toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
        }
    }

    public synchronized List<String> listPendingSyncBookIds(String deviceId) {
        List<String> ids = new ArrayList<>();
        for (CachedBookMeta m : listCachedBooks(deviceId)) {
            if (m.progressDirty || m.annotationsDirty || hasDirtyReadingTime(deviceId, m.bookId)) {
                ids.add(m.bookId);
            }
        }
        return ids;
    }

    public synchronized String buildOfflineLibraryJson(String deviceId) {
        JSONObject out = new JSONObject();
        try {
            JSONObject books = new JSONObject();
            for (CachedBookMeta m : listCachedBooks(deviceId)) {
                JSONObject item = new JSONObject();
                ReadingProgress p = m.localProgress != null ? m.localProgress : m.baseProgress;
                item.put("bookId", m.bookId);
                item.put("name", m.name);
                item.put("author", m.author);
                item.put("format", m.format);
                item.put("chapterIndex", p.chapterIndex + 1);
                item.put("chapterTotal", m.chapters.size());
                item.put("chapterTitle", m.currentChapterTitle());
                item.put("progressPct", m.computeProgressPct());
                item.put("finished", p.finished);
                item.put("context", p.context);
                item.put("dirty", m.progressDirty || m.annotationsDirty || hasDirtyReadingTime(deviceId, m.bookId));
                books.put(m.bookId, item);
            }
            out.put("books", books);
        } catch (Exception ignored) {
        }
        return out.toString();
    }

    public static void writeAtomic(File target, byte[] data) throws IOException {
        File parent = target.getParentFile();
        if (parent != null && !parent.exists() && !parent.mkdirs()) {
            throw new IOException("mkdir failed: " + parent);
        }
        File tmp = new File(parent, "." + target.getName() + ".tmp." + System.nanoTime());
        try (FileOutputStream fos = new FileOutputStream(tmp)) {
            fos.write(data);
            fos.getFD().sync();
        } catch (IOException e) {
            tmp.delete();
            throw e;
        }
        if (target.exists() && !target.delete()) {
            // On Android/POSIX rename overwrites atomically; delete fallback only if rename fails.
        }
        if (!tmp.renameTo(target)) {
            tmp.delete();
            throw new IOException("rename failed: " + target);
        }
    }

    private static JSONObject readJsonObject(File f) {
        String s = readUtf8(f);
        if (s == null || s.isEmpty()) return null;
        try {
            return new JSONObject(s);
        } catch (Exception e) {
            return null;
        }
    }

    private static JSONArray readJsonArray(File f) {
        String s = readUtf8(f);
        if (s == null || s.isEmpty()) return null;
        try {
            return new JSONArray(s);
        } catch (Exception e) {
            return null;
        }
    }

    private static String readUtf8(File f) {
        if (f == null || !f.isFile()) return null;
        try (FileInputStream fis = new FileInputStream(f);
             ByteArrayOutputStream bos = new ByteArrayOutputStream()) {
            byte[] buf = new byte[4096];
            int n;
            while ((n = fis.read(buf)) != -1) {
                bos.write(buf, 0, n);
            }
            return new String(bos.toByteArray(), StandardCharsets.UTF_8);
        } catch (IOException e) {
            return null;
        }
    }
}
