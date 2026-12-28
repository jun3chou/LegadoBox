package cn.legadobox.companion.reader;

import android.content.Context;
import cn.legadobox.companion.reader.ReaderModels.AiConfig;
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
import java.util.Calendar;
import java.util.Date;
import java.util.HashMap;
import java.util.Iterator;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.Executor;
import java.util.concurrent.atomic.AtomicReference;
import org.json.JSONArray;
import org.json.JSONObject;

public final class LocalLibraryStore {
    private final File rootDir;
    private static LocalLibraryStore instance;

    public interface TimeListener {
        void onTimeConfirmed(String deviceId, String day, long seconds);
    }

    private TimeListener timeListener;

    public synchronized void setTimeListener(TimeListener listener) {
        timeListener = listener;
    }

    public synchronized void removeTimeListener(TimeListener listener) {
        if (timeListener == listener) timeListener = null;
    }

    private String cachedLibrary, cachedDevice, cachedDay;
    private final ShelfProgress.Resolver shelfProgress = new ShelfProgress.Resolver();

    File shelfFile(String device) {
        return new File(deviceDir(device), "travel-shelf.json");
    }

    ShelfProgress displayProgress(String device, CachedBookMeta meta, JSONObject book, long updated) {
        return shelfProgress.resolve(getBookFile(device, meta.bookId, meta.format), meta, book, updated);
    }

    // Both activities operate on the same files. Use one monitor, including
    // for the snapshot/commit phases, never for network I/O.
    public static synchronized LocalLibraryStore shared(Context context) {
        if (instance == null) instance = new LocalLibraryStore(context);
        return instance;
    }

    synchronized void invalidateLibrary() {
        cachedLibrary = null;
    }


    public LocalLibraryStore(Context context) {
        this(new File(context.getFilesDir(), "reader_library"));
        try {
            File legacy = new File(context.getNoBackupFilesDir(), "reader-dav.bin");
            if (legacy.exists()) legacy.delete();
        } catch (Throwable ignored) {}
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

    private static final String[] COVER_EXTS = {"jpg", "png", "webp", "gif"};

    public synchronized File getCoverFile(String deviceId, String bookId) {
        File dir = bookDir(deviceId, bookId);
        for (String ext : COVER_EXTS) {
            File f = new File(dir, "cover." + ext);
            if (f.isFile() && f.length() > 0) return f;
        }
        return null;
    }

    // An EPUB extraction or an older installation has no recorded Kindle filename.
    synchronized String coverSource(String deviceId, String bookId) {
        String source = readUtf8(new File(bookDir(deviceId, bookId), "cover.source"));
        return source == null ? "" : source;
    }

    public synchronized void clearCoverFiles(String deviceId, String bookId) {
        clearOtherCovers(bookDir(deviceId, bookId), null);
    }

    private void clearOtherCovers(File dir, File keep) {
        invalidateLibrary();
        for (String ext : COVER_EXTS) {
            File f = new File(dir, "cover." + ext);
            if (!f.equals(keep) && f.exists()) f.delete();
        }
        new File(dir, "cover.none").delete();
        new File(dir, "cover.source").delete();
        new File(dir, "cover.gray-checked").delete();
    }

    public File saveCoverBytes(String deviceId, String bookId, byte[] bytes, String ext) {
        return saveCoverBytes(deviceId, bookId, bytes, ext, "");
    }

    synchronized File saveCoverBytes(String deviceId, String bookId, byte[] bytes, String ext, String source) {
        if (bytes == null || bytes.length == 0) return null;
        File dir = bookDir(deviceId, bookId);
        File target = new File(dir, "cover." + normalizeCoverExt(ext));
        try {
            // Keep the last usable cover until the new image has been committed.
            writeAtomic(target, bytes);
            clearOtherCovers(dir, target);
            if (!source.isEmpty()) writeAtomic(new File(dir, "cover.source"), source.getBytes(StandardCharsets.UTF_8));
            return target;
        } catch (IOException ignored) {
            return null;
        }
    }

    private static boolean isGrayscalePngBytes(byte[] hdr) {
        if (hdr == null || hdr.length < 26) return false;
        if ((hdr[0] & 0xff) != 0x89 || hdr[1] != 'P' || hdr[2] != 'N' || hdr[3] != 'G'
                || hdr[4] != '\r' || hdr[5] != '\n' || hdr[6] != 0x1a || hdr[7] != '\n') return false;
        if (hdr[12] != 'I' || hdr[13] != 'H' || hdr[14] != 'D' || hdr[15] != 'R') return false;
        int colorType = hdr[25] & 0xff;
        return colorType == 0 || colorType == 4;
    }

    private static boolean isGrayscalePngFile(File file) {
        if (file == null || !file.isFile() || file.length() < 26) return false;
        byte[] hdr = new byte[26];
        try (FileInputStream in = new FileInputStream(file)) {
            int off = 0;
            while (off < 26) {
                int r = in.read(hdr, off, 26 - off);
                if (r <= 0) return false;
                off += r;
            }
            return isGrayscalePngBytes(hdr);
        } catch (IOException ignored) {
            return false;
        }
    }

    public synchronized File ensureLocalCoverFile(String deviceId, String bookId) {
        File existing = getCoverFile(deviceId, bookId);
        File dir = bookDir(deviceId, bookId);
        File epub = new File(dir, "book.epub");
        if (existing != null) {
            if (epub.isFile() && epub.length() > 0
                    && existing.getName().toLowerCase(Locale.US).endsWith(".png")
                    && !coverSource(deviceId, bookId).endsWith(".img")
                    && isGrayscalePngFile(existing)) {
                File marker = new File(dir, "cover.gray-checked");
                String stamp = String.valueOf(existing.lastModified());
                if (!stamp.equals(readUtf8(marker))) {
                    LocalBookEngine.CoverData data = LocalBookEngine.extractEpubCover(epub);
                    if (data != null && data.bytes != null && data.bytes.length > 0 && !isGrayscalePngBytes(data.bytes)) {
                        File replaced = saveCoverBytes(deviceId, bookId, data.bytes, data.ext);
                        if (replaced != null) return replaced;
                    }
                    try {
                        writeAtomic(marker, stamp.getBytes(StandardCharsets.UTF_8));
                    } catch (IOException ignored) {
                    }
                }
            }
            return existing;
        }
        if (!epub.isFile() || epub.length() == 0) return null;
        File none = new File(dir, "cover.none");
        if (none.isFile() && none.lastModified() >= epub.lastModified()) return null;
        LocalBookEngine.CoverData data = LocalBookEngine.extractEpubCover(epub);
        if (data != null && data.bytes != null && data.bytes.length > 0) {
            return saveCoverBytes(deviceId, bookId, data.bytes, data.ext);
        }
        try {
            writeAtomic(none, new byte[0]);
        } catch (IOException ignored) {
        }
        return null;
    }

    private static String normalizeCoverExt(String ext) {
        if (ext == null) return "jpg";
        String low = ext.trim().toLowerCase(Locale.US);
        if ("jpeg".equals(low)) return "jpg";
        if ("png".equals(low) || "webp".equals(low) || "gif".equals(low) || "jpg".equals(low)) return low;
        return "jpg";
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
        invalidateLibrary();
        try {
            JSONArray arr = new JSONArray();
            for (CachedFont f : fonts) {
                arr.put(f.toJson());
            }
            writeAtomic(new File(fontsDir(), "index.json"), arr.toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
        }
    }

    // A settings fsync must never block the JS bridge or wait for a library sync.
    // The shared store also covers an immediate close/reopen on another activity.
    private final AtomicReference<ReaderSettings> pendingSettings = new AtomicReference<>();

    public ReaderSettings getSettings() {
        ReaderSettings pending = pendingSettings.get();
        if (pending != null) return pending;
        JSONObject obj = readJsonObject(new File(rootDir, "reader_settings.json"));
        return ReaderSettings.fromJson(obj);
    }

    public void saveSettings(ReaderSettings settings) {
        saveSettings(settings, Runnable::run);
    }

    void saveSettings(ReaderSettings settings, Executor executor) {
        if (settings == null) return;
        // Only the first edit schedules a writer. While it is queued or writing,
        // later edits replace its pending value without queuing another job.
        if (pendingSettings.getAndSet(settings) != null) return;
        executor.execute(() -> {
            ReaderSettings latest;
            do {
                latest = pendingSettings.get();
                writeSettings(latest);
            } while (!pendingSettings.compareAndSet(latest, null));
        });
    }

    private void writeSettings(ReaderSettings settings) {
        try {
            writeAtomic(new File(rootDir, "reader_settings.json"), settings.toJson().toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
        }
    }

    public synchronized AiConfig getAiConfig() {
        JSONObject obj = readJsonObject(new File(rootDir, "reader_ai_config.json"));
        return AiConfig.fromJson(obj);
    }

    public synchronized void saveAiConfig(AiConfig config) {
        if (config == null) return;
        try {
            writeAtomic(new File(rootDir, "reader_ai_config.json"), config.toJson().toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
        }
    }

    volatile long txtRevision;

    public synchronized CachedBookMeta getBookMeta(String deviceId, String bookId) {
        return readMeta(new File(bookDir(deviceId, bookId), "meta.json"));
    }

    private CachedBookMeta readMeta(File metaFile) {
        JSONObject obj = readJsonObject(metaFile);
        if (obj != null && obj.has("txtUpgrade")) {
            try {
                obj = finishTxtIndex(metaFile, obj.getJSONObject("txtUpgrade"));
            } catch (Exception e) {
                throw new IllegalStateException("TXT 目录更新未完成，已保留记录", e);
            }
        }
        return CachedBookMeta.fromJson(obj);
    }

    private static JSONArray savedMarks(List<ReaderAnnotation> list) throws Exception {
        JSONArray out = new JSONArray();
        for (ReaderAnnotation mark : list) out.put(mark.toJson().put("pending", mark.pending));
        return out;
    }

    // A single atomic journal switches the body, notes and index together. Replay
    // it before returning metadata if the process stopped between file renames.
    synchronized void installTxtIndex(String device, CachedBookMeta old, List<ReaderAnnotation> original,
                                     CachedBookMeta next, List<ReaderAnnotation> marks, File staged) throws Exception {
        File dir = bookDir(device, old.bookId);
        File meta = new File(dir, "meta.json");
        CachedBookMeta current = getBookMeta(device, old.bookId);
        JSONArray before = savedMarks(original);
        if (current == null || !old.toJson().toString().equals(current.toJson().toString())
                || !before.toString().equals(savedMarks(getAnnotations(device, old.bookId)).toString()))
            throw new IOException("阅读记录已变化，请重新同步");
        JSONObject backup = new JSONObject().put("meta", old.toJson()).put("marks", before);
        writeAtomic(new File(dir, "txt-before-index.json"), backup.toString().getBytes(StandardCharsets.UTF_8));
        JSONObject change = new JSONObject().put("meta", next.toJson()).put("marks", savedMarks(marks))
                .put("replaceBody", staged != null);
        if (staged != null && !staged.renameTo(new File(dir, ".indexed-body")))
            throw new IOException("无法暂存 TXT 正文");
        writeAtomic(meta, new JSONObject().put("txtUpgrade", change).toString().getBytes(StandardCharsets.UTF_8));
        finishTxtIndex(meta, change);
        invalidateLibrary();
    }

    private JSONObject finishTxtIndex(File meta, JSONObject change) throws Exception {
        File dir = meta.getParentFile();
        File staged = new File(dir, ".indexed-body");
        if (change.getBoolean("replaceBody") && staged.exists()
                && !staged.renameTo(new File(dir, "original.txt"))) throw new IOException("无法更新 TXT 正文");
        writeAtomic(new File(dir, "annotations.json"), change.getJSONArray("marks").toString().getBytes(StandardCharsets.UTF_8));
        JSONObject result = change.getJSONObject("meta");
        writeAtomic(meta, result.toString().getBytes(StandardCharsets.UTF_8));
        txtRevision++;
        return result;
    }

    public synchronized void saveBookMeta(String deviceId, CachedBookMeta meta) {
        invalidateLibrary();
        if (meta == null) return;
        // An evicted TXT still owns its old records. A DAV re-download cannot
        // silently attach those records to different byte ranges.
        if ("txt".equalsIgnoreCase(meta.format) && !getBookFile(deviceId, meta.bookId, meta.format).isFile()) {
            CachedBookMeta previous = getBookMeta(deviceId, meta.bookId);
            if (TxtIndexRecovery.missing(previous) && !meta.chapters.isEmpty()
                    && (previous.progressDirty || previous.annotationsDirty || previous.localProgress.offset > 0
                        || previous.localProgress.chapterIndex > 0 || !getAnnotations(deviceId, meta.bookId).isEmpty()))
                throw new IllegalStateException(TxtIndexRecovery.DIFFERENT);
        }
        try {
            File metaFile = new File(bookDir(deviceId, meta.bookId), "meta.json");
            writeAtomic(metaFile, meta.toJson().toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception e) {
            throw new IllegalStateException("书籍信息保存失败", e);
        }
    }

    static String resolveBookName(JSONObject book, String fallback) {
        String base = fallback != null ? fallback : "";
        if (book == null) return base;
        String name = book.optString("name", "").trim();
        return name.isEmpty() ? base : name;
    }

    static String resolveBookAuthor(JSONObject book, String fallback) {
        String base = fallback != null ? fallback : "";
        if (book == null || !book.has("author") || book.isNull("author")) return base;
        return book.optString("author", "").trim();
    }

    private static CachedBookMeta withBookMetadata(CachedBookMeta meta, String name, String author) {
        if (meta == null) return null;
        String nextName = name != null && !name.trim().isEmpty() ? name.trim() : meta.name;
        String nextAuthor = author != null ? author.trim() : meta.author;
        if (nextName.equals(meta.name) && nextAuthor.equals(meta.author)) return meta;
        return new CachedBookMeta(
                meta.bookId, nextName, nextAuthor, meta.format, meta.fileName,
                meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                meta.baseProgress, meta.localProgress, meta.remoteProgress,
                meta.progressDirty, meta.annotationsDirty, meta.lastSyncedAt, meta.cachedAt,
                meta.supersededRemote, meta.supersededAt, meta.remoteReadingSec, meta.lastOpenedAt, meta.shelfStamp
        );
    }

    synchronized CachedBookMeta syncBookMetadata(String deviceId, String bookId, String name, String author) {
        CachedBookMeta meta = getBookMeta(deviceId, bookId);
        CachedBookMeta updated = withBookMetadata(meta, name, author);
        if (updated != null && updated != meta) saveBookMeta(deviceId, updated);
        return updated;
    }

    synchronized void syncShelfMetadata(String deviceId, JSONObject shelf) {
        JSONArray items = shelf == null ? null : shelf.optJSONArray("items");
        if (items == null) return;
        for (int i = 0; i < items.length(); i++) {
            JSONObject book = items.optJSONObject(i);
            if (book == null) continue;
            String id = book.optString("id", "").trim();
            if (id.isEmpty()) continue;
            CachedBookMeta meta = getBookMeta(deviceId, id);
            CachedBookMeta updated = withBookMetadata(meta, resolveBookName(book, meta != null ? meta.name : ""), resolveBookAuthor(book, meta != null ? meta.author : ""));
            if (updated != null && updated != meta) saveBookMeta(deviceId, updated);
        }
    }

    synchronized CachedBookMeta reconcileWithShelf(String deviceId, String bookId) {
        CachedBookMeta meta = getBookMeta(deviceId, bookId);
        if (meta == null) return null;
        JSONObject shelf = readJsonObject(shelfFile(deviceId));
        JSONArray items = shelf == null ? null : shelf.optJSONArray("items");
        if (items == null) return meta;
        for (int i = 0; i < items.length(); i++) {
            JSONObject book = items.optJSONObject(i);
            if (book == null || !bookId.equals(book.optString("id", "").trim())) continue;
            CachedBookMeta updated = withBookMetadata(meta, resolveBookName(book, meta.name), resolveBookAuthor(book, meta.author));
            if (updated != meta) saveBookMeta(deviceId, updated);
            return updated;
        }
        return meta;
    }

    public synchronized List<CachedBookMeta> listCachedBooks(String deviceId) {
        List<CachedBookMeta> out = new ArrayList<>();
        File booksRoot = new File(deviceDir(deviceId), "books");
        File[] dirs = booksRoot.listFiles();
        if (dirs == null) return out;
        for (File d : dirs) {
            if (!d.isDirectory()) continue;
            CachedBookMeta meta = readMeta(new File(d, "meta.json"));
            if (meta != null && !meta.bookId.isEmpty() && getBookFile(deviceId, meta.bookId, meta.format).length() > 0) {
                out.add(meta);
            }
        }
        return out;
    }

    public synchronized void touchBookOpened(String deviceId, String bookId) {
        CachedBookMeta meta = getBookMeta(deviceId, bookId);
        if (meta == null) return;
        long now = System.currentTimeMillis() / 1000L;
        if (now <= meta.lastOpenedAt) return;
        saveBookMeta(deviceId, new CachedBookMeta(
                meta.bookId, meta.name, meta.author, meta.format, meta.fileName,
                meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                meta.baseProgress, meta.localProgress, meta.remoteProgress,
                meta.progressDirty, meta.annotationsDirty, meta.lastSyncedAt, meta.cachedAt,
                meta.supersededRemote, meta.supersededAt, meta.remoteReadingSec, now, meta.shelfStamp
        ));
    }

    // One local undo point per cached edition. A failed save must leave the
    // previous position in the book metadata, never silently discard it.
    synchronized void rememberBeforeSync(String device, CachedBookMeta meta, ReadingProgress next) throws IOException {
        ReadingProgress prior = meta.localProgress;
        if (prior.samePosition(next) || prior.localOnly
                || (!prior.finished && prior.offset == 0 && prior.context.trim().isEmpty())) return;
        try {
            JSONObject saved = prior.toJson().put("cachedAt", meta.cachedAt).put("etag", meta.fileEtag);
            writeAtomic(new File(bookDir(device, meta.bookId), "before-sync.json"),
                    saved.toString().getBytes(StandardCharsets.UTF_8));
        } catch (org.json.JSONException e) {
            throw new IOException("无法保留同步前的位置", e);
        }
    }

    synchronized ReadingProgress beforeSync(String device, CachedBookMeta meta) {
        JSONObject saved = readJsonObject(new File(bookDir(device, meta.bookId), "before-sync.json"));
        if (saved == null || saved.optLong("cachedAt", -1) != meta.cachedAt
                || !meta.fileEtag.equals(saved.optString("etag"))) return null;
        ReadingProgress prior = ReadingProgress.fromJson(saved);
        return prior.chapterIndex >= 0 && prior.chapterIndex < meta.chapters.size()
                && !prior.samePosition(meta.localProgress) ? prior : null;
    }

    public synchronized void saveLocalProgress(String deviceId, String bookId, ReadingProgress progress) {
        CachedBookMeta meta = getBookMeta(deviceId, bookId);
        if (meta == null || progress == null) return;
        boolean dirty = !progress.samePosition(meta.baseProgress)
                || (TxtIndexRecovery.missing(meta) && !progress.context.equals(meta.baseProgress.context));
        long openedAt = Math.max(meta.lastOpenedAt, progress.updatedAt);
        CachedBookMeta updated = new CachedBookMeta(
                meta.bookId, meta.name, meta.author, meta.format, meta.fileName,
                meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                meta.baseProgress, progress, meta.remoteProgress,
                dirty, meta.annotationsDirty, meta.lastSyncedAt, meta.cachedAt,
                meta.supersededRemote, meta.supersededAt, meta.remoteReadingSec, openedAt, meta.shelfStamp
        );
        saveBookMeta(deviceId, updated);
    }

    public synchronized List<ReaderAnnotation> getAnnotations(String deviceId, String bookId) {
        File f = new File(bookDir(deviceId, bookId), "annotations.json");
        JSONArray arr = readJsonArray(f);
        if (arr == null && f.exists()) throw new IllegalStateException("本地笔记读取失败，已保留原文件");
        List<ReaderAnnotation> out = new ArrayList<>();
        if (arr != null) {
            for (int i = 0; i < arr.length(); i++) {
                ReaderAnnotation a = ReaderAnnotation.fromJson(arr.optJSONObject(i));
                if (a == null) throw new IllegalStateException("本地笔记格式错误");
                out.add(a);
            }
        }
        return out;
    }

    public synchronized void replaceAnnotations(String deviceId, String bookId, List<ReaderAnnotation> list, boolean markDirty) {
        invalidateLibrary();
        try {
            JSONArray arr = new JSONArray();
            if (list != null) {
                for (ReaderAnnotation a : list) {
                    arr.put(a.toJson().put("pending", markDirty && a.pending));
                }
            }
            writeAtomic(new File(bookDir(deviceId, bookId), "annotations.json"), arr.toString().getBytes(StandardCharsets.UTF_8));
            CachedBookMeta meta = getBookMeta(deviceId, bookId);
            if (meta != null && meta.annotationsDirty != markDirty) {
                saveBookMeta(deviceId, new CachedBookMeta(
                        meta.bookId, meta.name, meta.author, meta.format, meta.fileName,
                        meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                        meta.baseProgress, meta.localProgress, meta.remoteProgress,
                        meta.progressDirty, markDirty, meta.lastSyncedAt, meta.cachedAt,
                        meta.supersededRemote, meta.supersededAt, meta.remoteReadingSec, meta.lastOpenedAt, meta.shelfStamp
                ));
            }
        } catch (Exception e) {
            throw new IllegalStateException("笔记保存失败", e);
        }
    }

    // A migration or a pull on a reflowed page can change several points together.
    // Apply only those points to the latest snapshot, including any concurrent sync.
    synchronized List<ReaderAnnotation> updateBookmarks(String device, String book, JSONArray changes) throws Exception {
        CachedBookMeta meta = getBookMeta(device, book);
        if (meta == null) throw new IOException("书籍未缓存");
        List<ReaderAnnotation> list = getAnnotations(device, book);
        long now = System.currentTimeMillis() / 1000L;
        boolean changed = false;
        for (int n = 0; n < changes.length(); n++) {
            JSONObject change = changes.getJSONObject(n);
            int chapter = change.getInt("chapter");
            long start = change.getLong("start");
            int count = TxtIndexRecovery.missing(meta)
                    ? TxtReader.partCount(meta.fileSize) : meta.chapters.size();
            if (chapter < 0 || chapter >= count || start < 0)
                throw new IOException("书签位置无效");
            String key = String.valueOf(chapter);
            boolean remove = change.has("remove");
            boolean present = false;
            for (int i = 0; i < list.size(); i++) {
                ReaderAnnotation a = list.get(i);
                if (!"bookmark".equals(a.kind) || a.start != start
                        || !key.equals(a.chapter.substring(a.chapter.lastIndexOf('/') + 1))) continue;
                if (remove) {
                    if (!a.deleted && a.id.equals(change.getString("remove"))) {
                        list.set(i, ReaderAnnotation.fromJson(a.toJson().put("deleted", true)
                                .put("updatedAt", now).put("pending", true)));
                        changed = true;
                    }
                } else if (a.deleted) {
                    // A restored point needs a fresh nonce after a DAV deletion.
                    list.remove(i--);
                } else present = true;
            }
            if (remove || present) continue;
            String nonce = UUID.randomUUID().toString().replace("-", "");
            String excerpt = NativeReaderData.fit(change.optString("quote", change.optString("after")), 96, false);
            ReaderAnnotation point = new ReaderAnnotation("m_" + nonce, "bookmark", key, excerpt, "", start, start, now, false);
            list.add(ReaderAnnotation.fromJson(point.toJson().put("syncNonce", nonce)
                    .put("before", NativeReaderData.fit(change.optString("before"), 48, true))
                    .put("after", NativeReaderData.fit(change.optString("after"), 48, false))
                    .put("uniqueQuote", change.optBoolean("uniqueQuote")).put("pending", true)));
            changed = true;
        }
        if (changed) replaceAnnotations(device, book, list, true);
        return list;
    }

    public synchronized List<ReaderAnnotation> upsertAnnotation(String deviceId, String bookId, ReaderAnnotation ann) {
        List<ReaderAnnotation> list = getAnnotations(deviceId, bookId);
        boolean replaced = false;
        for (int i = 0; i < list.size(); i++) {
            if (list.get(i).id.equals(ann.id)) {
                list.set(i, ann.withOrigin(list.get(i),true));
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
                list.set(i, new ReaderAnnotation(cur.id, cur.kind, cur.chapter, cur.quote, cur.note, cur.start, cur.end, now, true).withOrigin(cur,true));
                break;
            }
        }
        replaceAnnotations(deviceId, bookId, list, true);
        return list;
    }

    public synchronized void addReadingSeconds(String deviceId, String bookId, int seconds) {
        invalidateLibrary();
        if (seconds <= 0 || bookId == null || bookId.trim().isEmpty()) return;
        File f = new File(deviceDir(deviceId), "reading_time.json");
        JSONObject root = readJsonObject(f);
        if (root == null && f.exists()) throw new IllegalStateException("本地时长账本读取失败");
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
            JSONObject pendingDays = bookObj.optJSONObject("pendingDays");
            if (pendingDays == null) {
                pendingDays = new JSONObject();
                bookObj.put("pendingDays", pendingDays);
            }
            pendingDays.put(day, pendingDays.optLong(day, 0) + seconds);
            bookObj.put("pendingSec", bookObj.optLong("pendingSec", 0) + seconds);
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

    public synchronized long getPendingReadingSeconds(String deviceId, String bookId) {
        File f = new File(deviceDir(deviceId), "reading_time.json");
        JSONObject root = readJsonObject(f);
        if (root == null) return 0L;
        JSONObject bookObj = root.optJSONObject(bookId);
        return bookObj != null ? Math.max(0L, bookObj.optLong("pendingSec", 0)) : 0L;
    }

    public synchronized void clearReadingTimeDirty(String deviceId, String bookId) {
        invalidateLibrary();
        File f = new File(deviceDir(deviceId), "reading_time.json");
        JSONObject root = readJsonObject(f);
        if (root == null) return;
        JSONObject bookObj = root.optJSONObject(bookId);
        if (bookObj == null) return;
        try {
            bookObj.put("dirty", false);
            bookObj.put("pendingSec", 0);
            bookObj.remove("pendingDays");
            writeAtomic(f, root.toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
        }
    }

    static final class SyncSnapshot {
        final CachedBookMeta meta;
        final List<ReaderAnnotation> annotations;
        final Map<String, Long> seconds;

        SyncSnapshot(CachedBookMeta meta, List<ReaderAnnotation> annotations, Map<String, Long> seconds) {
            this.meta = meta;
            this.annotations = annotations;
            this.seconds = seconds;
        }
    }

    synchronized SyncSnapshot snapshot(String device, String book) {
        CachedBookMeta meta = getBookMeta(device, book);
        return new SyncSnapshot(meta, meta != null && meta.annotationsDirty ? getAnnotations(device, book) : null,
                hasDirtyReadingTime(device, book) ? getBookReadingTime(device, book) : null);
    }

    // A response acknowledges the submitted snapshot only. Reading, editing
    // and recording time continue independently while the network is busy.
    synchronized boolean commitSync(String device, SyncSnapshot sent, CachedBookMeta result,
                                    List<ReaderAnnotation> annotations) throws IOException {
        return commitSync(device, sent, result, annotations, 0);
    }

    synchronized boolean commitSync(String device, SyncSnapshot sent, CachedBookMeta result,
                                    List<ReaderAnnotation> annotations, long acceptedSeconds) throws IOException {
        String book = result.bookId;
        CachedBookMeta latest = getBookMeta(device, book);
        if (latest == null || latest.cachedAt != sent.meta.cachedAt) {
            throw new IOException("书籍缓存已变更");
        }
        boolean moved = latest.localProgress.localOnly != sent.meta.localProgress.localOnly
                || !latest.localProgress.samePosition(sent.meta.localProgress)
                || !latest.localProgress.context.equals(sent.meta.localProgress.context)
                || latest.localProgress.updatedAt != sent.meta.localProgress.updatedAt;
        boolean edited = false;
        if (latest.annotationsDirty) {
            List<ReaderAnnotation> current = getAnnotations(device, book);
            Map<String, ReaderAnnotation> submitted = new HashMap<>();
            if (sent.annotations != null) {
                for (ReaderAnnotation item : sent.annotations) submitted.put(item.id, item);
            }
            for (int i = 0; i < current.size(); i++) {
                ReaderAnnotation item = current.get(i);
                if (!item.pending) continue;
                if (sameAnnotation(item, submitted.get(item.id))) {
                    current.set(i, item.acknowledged());
                } else {
                    edited = true;
                }
            }
            // Preserve the editor's local ids until its next clean refresh.
            if (edited && sent.annotations != null) replaceAnnotations(device, book, current, true);
        }
        if (!edited && annotations != null) replaceAnnotations(device, book, annotations, false);
        ReadingProgress local = moved ? latest.localProgress : result.localProgress;
        rememberBeforeSync(device, latest, local);
        boolean dirty = moved ? !local.samePosition(result.baseProgress) : result.progressDirty;
        saveBookMeta(device, new CachedBookMeta(
                book, result.name, result.author, result.format, result.fileName,
                result.fileSize, result.fileEtag, result.hasCover, result.chapters,
                result.baseProgress, local, result.remoteProgress, dirty, edited,
                result.lastSyncedAt, result.cachedAt, result.supersededRemote, result.supersededAt,
                result.remoteReadingSec, Math.max(result.lastOpenedAt, latest.lastOpenedAt), result.shelfStamp));
        if (sent.seconds != null) acknowledgeSeconds(device, book, sent.seconds, acceptedSeconds);
        return dirty || edited || hasDirtyReadingTime(device, book);
    }

    private static boolean sameAnnotation(ReaderAnnotation a, ReaderAnnotation b) {
        return b != null && b.pending && a.updatedAt == b.updatedAt && a.deleted == b.deleted
                && a.note.equals(b.note) && a.kind.equals(b.kind) && a.quote.equals(b.quote)
                && a.chapter.equals(b.chapter) && a.start == b.start && a.end == b.end;
    }

    synchronized void acknowledgeSeconds(String device, String book, Map<String, Long> sent,
                                    long acceptedSeconds) throws IOException {
        File file = new File(deviceDir(device), "reading_time.json");
        JSONObject root = readJsonObject(file);
        try {
            if (root == null) throw new IOException("本地时长账本读取失败");
            JSONObject item = root.getJSONObject(book);
            JSONObject days = item.getJSONObject("days");
            JSONObject prior = item.optJSONObject("pendingDays");
            String today = new SimpleDateFormat("yyyyMMdd", Locale.US).format(new Date());
            long submittedToday = 0, submittedOtherDays = 0;
            JSONObject pending = new JSONObject();
            long remaining = 0;
            for (Iterator<String> it = days.keys(); it.hasNext();) {
                String day = it.next();
                long delta = days.optLong(day) - sent.getOrDefault(day, 0L);
                // The user may have kept reading while this snapshot was on the wire.
                if (prior != null) {
                    long submitted = Math.max(0, prior.optLong(day) - Math.max(0, delta));
                    if (day.equals(today)) submittedToday = submitted;
                    else submittedOtherDays += submitted;
                }
                if (delta > 0) {
                    pending.put(day, delta);
                    remaining += delta;
                }
            }
            item.put("dirty", remaining > 0).put("pendingSec", remaining).put("pendingDays", pending);
            writeAtomic(file, root.toString().getBytes(StandardCharsets.UTF_8));
            invalidateLibrary();
            // The server only reports a multi-day delta. Credit the part guaranteed
            // to be today, leaving ambiguous retried days to the next discovery.
            long confirmed = Math.min(submittedToday, acceptedSeconds - submittedOtherDays);
            if (confirmed > 0 && timeListener != null) timeListener.onTimeConfirmed(device, today, confirmed);
        } catch (org.json.JSONException e) {
            throw new IOException("本地时长账本格式异常", e);
        }
    }

    /** Evict only the original. Keep the chapter map, notes and sync ledger. */
    synchronized boolean evictOriginal(String deviceId, String bookId) {
        CachedBookMeta meta = getBookMeta(deviceId, bookId);
        if (meta == null || meta.progressDirty || meta.annotationsDirty || hasDirtyReadingTime(deviceId, bookId)) return false;
        File file = getBookFile(deviceId, bookId, meta.format);
        if (!file.isFile() || !file.delete()) return false;
        invalidateLibrary();
        return true;
    }

    public synchronized boolean deleteCachedBook(String deviceId, String bookId) {
        invalidateLibrary();
        if (bookId == null || bookId.trim().isEmpty()) return false;
        File dir = bookDir(deviceId, bookId);
        boolean existed = dir.exists();
        boolean removed = deleteRecursive(dir);
        // The Kindle deduplicates cumulative device/book/day counters. Keep
        // the high-water marks (and any pending seconds) across a re-download.
        return !existed || removed;
    }

    public synchronized boolean deleteCachedFont(String fileName) {
        invalidateLibrary();
        File f = getFontFile(fileName);
        if (f == null) return false;
        return f.delete();
    }

    private static boolean deleteRecursive(File target) {
        if (target == null || !target.exists()) return true;
        if (target.isDirectory()) {
            File[] children = target.listFiles();
            if (children != null) {
                for (File c : children) {
                    deleteRecursive(c);
                }
            }
        }
        return target.delete();
    }

    private static long computeDirBytes(File dir) {
        if (dir == null || !dir.exists()) return 0L;
        if (dir.isFile()) return Math.max(0L, dir.length());
        long sum = 0L;
        File[] children = dir.listFiles();
        if (children != null) {
            for (File c : children) {
                sum += computeDirBytes(c);
            }
        }
        return sum;
    }

    private static String weekStartYmd(Date now) {
        Calendar cal = Calendar.getInstance();
        cal.setTime(now);
        int dow = cal.get(Calendar.DAY_OF_WEEK); // Sun=1, Mon=2..Sat=7
        int delta = (dow + 5) % 7; // days since Monday
        cal.add(Calendar.DAY_OF_MONTH, -delta);
        return new SimpleDateFormat("yyyyMMdd", Locale.US).format(cal.getTime());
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
        String day = new SimpleDateFormat("yyyyMMdd", Locale.US).format(new Date());
        if (cachedLibrary != null && deviceId.equals(cachedDevice) && day.equals(cachedDay)) return cachedLibrary;
        JSONObject out = new JSONObject();
        try {
            JSONObject books = new JSONObject();
            JSONObject shelf = readJsonObject(shelfFile(deviceId));
            long shelfAt = shelf == null ? 0L : shelf.optLong("updated");
            JSONArray items = shelf == null ? null : shelf.optJSONArray("items");
            Map<String, JSONObject> byId = new HashMap<>();
            for (int i = 0; items != null && i < items.length(); i++) {
                JSONObject book = items.optJSONObject(i);
                if (book != null && PocketLibrary.eligible(book)) byId.put(book.optString("id"), book);
            }
            Date nowDate = new Date();
            String todayYmd = new SimpleDateFormat("yyyyMMdd", Locale.US).format(nowDate);
            String yearPrefix = todayYmd.substring(0, 4);
            String weekStart = weekStartYmd(nowDate);
            JSONObject rtRoot = readJsonObject(new File(deviceDir(deviceId), "reading_time.json"));

            int cachedCount = 0;
            int dirtyCount = 0;
            long booksBytes = 0L;
            long pendingTodaySec = 0L;
            long pendingWeekSec = 0L;
            long pendingTotalSec = 0L;
            Map<String, Long> aggPendingDays = new HashMap<>();
            String recentBookId = "";
            long recentBookOpenedAt = 0L;

            for (CachedBookMeta m : listCachedBooks(deviceId)) {
                cachedCount++;
                JSONObject item = new JSONObject();
                ReadingProgress p = m.localProgress != null ? m.localProgress : m.baseProgress;
                boolean hasLocalCover = ensureLocalCoverFile(deviceId, m.bookId) != null;
                long localBytes = computeDirBytes(bookDir(deviceId, m.bookId));
                booksBytes += localBytes;

                long phoneOpenedAt = Math.max(m.lastOpenedAt, (m.progressDirty && p != null) ? p.updatedAt : 0L);
                if (phoneOpenedAt > recentBookOpenedAt) {
                    recentBookOpenedAt = phoneOpenedAt;
                    recentBookId = m.bookId;
                }

                long bookPendingSec = 0L;
                long bookPendingYearSec = 0L;
                boolean bookTimeDirty = false;
                if (rtRoot != null) {
                    JSONObject bookRt = rtRoot.optJSONObject(m.bookId);
                    if (bookRt != null && bookRt.optBoolean("dirty", false)) {
                        bookTimeDirty = true;
                        bookPendingSec = Math.max(0L, bookRt.optLong("pendingSec", 0));
                        JSONObject pDays = bookRt.optJSONObject("pendingDays");
                        if (pDays != null && pDays.length() > 0) {
                            Iterator<String> keys = pDays.keys();
                            while (keys.hasNext()) {
                                String k = keys.next();
                                long v = Math.max(0L, pDays.optLong(k, 0));
                                if (v <= 0) continue;
                                aggPendingDays.put(k, aggPendingDays.getOrDefault(k, 0L) + v);
                                pendingTotalSec += v;
                                if (k.startsWith(yearPrefix)) bookPendingYearSec += v;
                                if (k.equals(todayYmd)) pendingTodaySec += v;
                                if (k.compareTo(weekStart) >= 0 && k.compareTo(todayYmd) <= 0) pendingWeekSec += v;
                            }
                        } else if (bookPendingSec > 0) {
                            // Legacy fallback for dirty entries created before pendingDays existed.
                            JSONObject days = bookRt.optJSONObject("days");
                            pendingTotalSec += bookPendingSec;
                            if (days != null && days.optLong(todayYmd, 0) > 0) {
                                aggPendingDays.put(todayYmd, aggPendingDays.getOrDefault(todayYmd, 0L) + bookPendingSec);
                                bookPendingYearSec += bookPendingSec;
                                pendingTodaySec += bookPendingSec;
                                pendingWeekSec += bookPendingSec;
                            }
                        }
                    }
                }

                boolean dirty = m.progressDirty || m.annotationsDirty || bookTimeDirty;
                if (dirty) dirtyCount++;

                JSONObject shelfBook = byId.get(m.bookId);
                item.put("bookId", m.bookId);
                item.put("name", resolveBookName(shelfBook, m.name));
                item.put("author", resolveBookAuthor(shelfBook, m.author));
                item.put("format", m.format);
                ShelfProgress display = displayProgress(deviceId, m, shelfBook, shelfAt);
                item.put("chapterIndex", display.index);
                item.put("chapterTotal", display.total);
                item.put("chapterTitle", display.title);
                item.put("progressPct", display.percent);
                item.put("finished", display.finished);
                item.put("context", p.context);
                item.put("dirty", dirty);
                item.put("hasLocalCover", hasLocalCover);
                item.put("lastOpenedAt", phoneOpenedAt);
                item.put("cachedAt", m.cachedAt);
                item.put("localBytes", localBytes);
                item.put("pendingReadingSec", bookPendingSec);
                item.put("pendingYearSec", bookPendingYearSec);
                books.put(m.bookId, item);
            }

            JSONArray fontsArr = new JSONArray();
            int fontsCount = 0;
            long fontsBytes = 0L;
            for (CachedFont cf : listCachedFonts()) {
                if (!cf.downloaded) continue;
                File ff = getFontFile(cf.name);
                if (ff == null || !ff.isFile()) continue;
                long sz = ff.length();
                fontsCount++;
                fontsBytes += sz;
                JSONObject fo = new JSONObject();
                fo.put("name", cf.name);
                fo.put("displayName", cf.displayName);
                fo.put("size", sz);
                fontsArr.put(fo);
            }

            JSONObject pendingDaysObj = new JSONObject();
            for (Map.Entry<String, Long> e : aggPendingDays.entrySet()) {
                pendingDaysObj.put(e.getKey(), e.getValue());
            }

            JSONObject stats = new JSONObject();
            stats.put("cachedBooksCount", cachedCount);
            stats.put("dirtyBooksCount", dirtyCount);
            stats.put("booksBytes", booksBytes);
            stats.put("fontsCount", fontsCount);
            stats.put("fontsBytes", fontsBytes);
            stats.put("totalBytes", booksBytes + fontsBytes);
            stats.put("pendingTodaySec", pendingTodaySec);
            stats.put("pendingWeekSec", pendingWeekSec);
            stats.put("pendingTotalSec", pendingTotalSec);
            stats.put("pendingDays", pendingDaysObj);
            stats.put("recentBookId", recentBookId);
            stats.put("recentBookOpenedAt", recentBookOpenedAt);

            out.put("books", books);
            out.put("stats", stats);
            out.put("fonts", fontsArr);
            cachedDevice = deviceId;
            cachedDay = day;
            cachedLibrary = out.toString();
            return cachedLibrary;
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
        if (!tmp.renameTo(target)) {
            tmp.delete();
            throw new IOException("rename failed: " + target);
        }
    }

    static JSONObject readJsonObject(File f) {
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
