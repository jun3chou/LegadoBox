package cn.legadobox.companion.reader;

import cn.legadobox.companion.model.DeviceModels.DiscoveredDevice;
import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.reader.ReaderModels.CachedBookMeta;
import cn.legadobox.companion.reader.ReaderModels.CachedFont;
import cn.legadobox.companion.reader.ReaderModels.ChapterEntry;
import cn.legadobox.companion.reader.ReaderModels.ReaderAnnotation;
import cn.legadobox.companion.reader.ReaderModels.ReadingProgress;
import cn.legadobox.companion.reader.ReaderModels.SyncConflict;
import cn.legadobox.companion.reader.ReaderModels.SyncResult;
import java.io.BufferedOutputStream;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import org.json.JSONArray;
import org.json.JSONObject;

public final class ReaderSyncManager {
    private static final long AUTO_PRECACHE_MAX_BYTES = 100L * 1024L * 1024L;

    private final LocalLibraryStore store;
    private final String clientId;
    private final String clientName;

    public ReaderSyncManager(LocalLibraryStore store, String clientId, String clientName) {
        this.store = store;
        this.clientId = clientId != null && !clientId.trim().isEmpty() ? clientId.trim() : "android-reader";
        this.clientName = clientName != null ? clientName : "Android";
    }

    public static final class CacheResult {
        public final boolean ok;
        public final boolean needsAuth;
        public final String error;
        public final CachedBookMeta meta;

        public CacheResult(boolean ok, boolean needsAuth, String error, CachedBookMeta meta) {
            this.ok = ok;
            this.needsAuth = needsAuth;
            this.error = error != null ? error : "";
            this.meta = meta;
        }
    }

    public CacheResult cacheBookFromKindle(DiscoveredDevice dev, String token, String bookId) {
        if (dev == null || dev.ip == null || dev.ip.trim().isEmpty()) {
            return new CacheResult(false, false, "设备未连接", null);
        }
        try {
            String encId = URLEncoder.encode(bookId, StandardCharsets.UTF_8.name());
            HttpJsonResp resp = getJson(dev.ip, dev.port, "/api/reader/bundle?id=" + encId, token, 4000, 12000);
            if (resp.code == 401) return new CacheResult(false, true, "需要重新验证 Kindle", null);
            if (resp.code != 200 || resp.json == null || !resp.json.optBoolean("ok", false)) {
                String err = resp.json != null ? resp.json.optString("error", "获取书籍信息失败") : "获取书籍信息失败（HTTP " + resp.code + "）";
                return new CacheResult(false, false, err, null);
            }

            JSONObject bookObj = resp.json.optJSONObject("book");
            String format = resp.json.optString("format", "txt");
            String fileName = resp.json.optString("fileName", "");
            long fileSize = resp.json.optLong("fileSize", 0);
            String fileEtag = resp.json.optString("fileEtag", "");
            List<ChapterEntry> chapters = parseChapters(resp.json.optJSONArray("chapters"));
            ReadingProgress remoteProg = ReadingProgress.fromJson(resp.json.optJSONObject("progress"));
            List<ReaderAnnotation> remoteAnns = parseAnnotations(resp.json.optJSONArray("annotations"));
            saveFontsFromBundle(resp.json.optJSONArray("fonts"));

            CachedBookMeta existing = store.getBookMeta(dev.deviceId, bookId);
            File targetFile = store.getBookFile(dev.deviceId, bookId, format);
            String prevEtag = (existing != null && targetFile.isFile() && targetFile.length() > 0) ? existing.fileEtag : "";

            int dlCode = downloadFile(dev.ip, dev.port, "/api/reader/file?id=" + encId, token, prevEtag, targetFile);
            if (dlCode == 401) return new CacheResult(false, true, "需要重新验证 Kindle", null);
            if (dlCode != 200 && dlCode != 304) {
                return new CacheResult(false, false, "下载书籍文件失败（HTTP " + dlCode + "）", null);
            }

            ReadingProgress baseProg = existing != null ? existing.baseProgress : remoteProg;
            ReadingProgress localProg = existing != null && existing.progressDirty ? existing.localProgress : remoteProg;
            boolean progDirty = existing != null && existing.progressDirty;
            boolean annDirty = existing != null && existing.annotationsDirty;

            long now = System.currentTimeMillis() / 1000L;
            CachedBookMeta meta = new CachedBookMeta(
                    bookId,
                    bookObj != null ? bookObj.optString("name", bookId) : bookId,
                    bookObj != null ? bookObj.optString("author", "") : "",
                    format,
                    fileName,
                    fileSize,
                    fileEtag,
                    bookObj != null && bookObj.optBoolean("hasCover", false),
                    chapters,
                    baseProg,
                    localProg,
                    remoteProg,
                    progDirty,
                    annDirty,
                    now,
                    existing != null && existing.cachedAt > 0 ? existing.cachedAt : now
            );
            store.saveBookMeta(dev.deviceId, meta);
            if (!annDirty) {
                store.replaceAnnotations(dev.deviceId, bookId, remoteAnns, false);
            }
            return new CacheResult(true, false, "", meta);
        } catch (Throwable e) {
            String msg = e.getMessage() != null && !e.getMessage().isEmpty() ? e.getMessage() : e.getClass().getSimpleName();
            return new CacheResult(false, false, "缓存失败：" + msg, null);
        }
    }

    public void autoPrecacheRecentBook(DiscoveredDevice dev, String token, String recentBookId) {
        if (dev == null || recentBookId == null || recentBookId.trim().isEmpty()) return;
        try {
            String encId = URLEncoder.encode(recentBookId, StandardCharsets.UTF_8.name());
            HttpJsonResp resp = getJson(dev.ip, dev.port, "/api/reader/bundle?id=" + encId, token, 3000, 8000);
            if (resp.code != 200 || resp.json == null || !resp.json.optBoolean("ok", false)) return;
            long fileSize = resp.json.optLong("fileSize", 0);
            if (fileSize <= 0 || fileSize > AUTO_PRECACHE_MAX_BYTES) return;
            CachedBookMeta existing = store.getBookMeta(dev.deviceId, recentBookId);
            String remoteEtag = resp.json.optString("fileEtag", "");
            File existingFile = store.getBookFileIfPresent(dev.deviceId, recentBookId);
            if (existing != null && existingFile != null && remoteEtag.equals(existing.fileEtag)) {
                // Book file unchanged; if local is clean, silently refresh remote progress & annotations.
                if (!existing.progressDirty && !existing.annotationsDirty) {
                    ReadingProgress remoteProg = ReadingProgress.fromJson(resp.json.optJSONObject("progress"));
                    List<ReaderAnnotation> remoteAnns = parseAnnotations(resp.json.optJSONArray("annotations"));
                    CachedBookMeta refreshed = new CachedBookMeta(
                            existing.bookId, existing.name, existing.author, existing.format, existing.fileName,
                            existing.fileSize, existing.fileEtag, existing.hasCover,
                            parseChapters(resp.json.optJSONArray("chapters")),
                            remoteProg, remoteProg, remoteProg,
                            false, false, System.currentTimeMillis() / 1000L, existing.cachedAt
                    );
                    store.saveBookMeta(dev.deviceId, refreshed);
                    store.replaceAnnotations(dev.deviceId, recentBookId, remoteAnns, false);
                }
                return;
            }
            cacheBookFromKindle(dev, token, recentBookId);
        } catch (Exception ignored) {
        }
    }

    public List<CachedFont> fetchKindleFonts(DiscoveredDevice dev, String token) {
        List<CachedFont> local = store.listCachedFonts();
        if (dev == null || dev.ip == null || dev.ip.trim().isEmpty()) return local;
        try {
            HttpJsonResp resp = getJson(dev.ip, dev.port, "/api/fonts", token, 2500, 5000);
            if (resp.code == 200 && resp.json != null && resp.json.optBoolean("ok", false)) {
                saveFontsFromBundle(resp.json.optJSONArray("items"));
                return store.listCachedFonts();
            }
        } catch (Exception ignored) {
        }
        return local;
    }

    public boolean downloadKindleFont(DiscoveredDevice dev, String token, String fontName) {
        if (dev == null || fontName == null || fontName.trim().isEmpty()) return false;
        try {
            String safe = new File(fontName.trim()).getName();
            if (!safe.equals(fontName.trim())) return false;
            File target = new File(store.fontsDir(), safe);
            String enc = URLEncoder.encode(safe, StandardCharsets.UTF_8.name());
            int code = downloadFile(dev.ip, dev.port, "/api/fonts/file?name=" + enc, token, "", target);
            return code == 200 && target.isFile() && target.length() > 0;
        } catch (Exception e) {
            return false;
        }
    }

    public SyncResult syncBookWithKindle(DiscoveredDevice dev, String token, String bookId, String resolution) {
        if (dev == null || dev.ip == null || dev.ip.trim().isEmpty()) {
            return new SyncResult(false, false, false, null, "设备离线，已保留本地记录", 0);
        }
        CachedBookMeta meta = store.getBookMeta(dev.deviceId, bookId);
        if (meta == null) {
            return new SyncResult(false, false, false, null, "本地未找到该书缓存", 0);
        }
        try {
            String encId = URLEncoder.encode(bookId, StandardCharsets.UTF_8.name());
            HttpJsonResp bundleResp = getJson(dev.ip, dev.port, "/api/reader/bundle?id=" + encId, token, 3500, 8000);
            if (bundleResp.code == 401) {
                return new SyncResult(false, false, true, null, "需要重新验证 Kindle", 0);
            }
            if (bundleResp.code != 200 || bundleResp.json == null || !bundleResp.json.optBoolean("ok", false)) {
                String err = bundleResp.json != null ? bundleResp.json.optString("error", "拉取 Kindle 进度失败") : "拉取失败";
                return new SyncResult(false, false, false, null, err, 0);
            }

            if (bundleResp.json.optBoolean("legadoRunning", false)) {
                return new SyncResult(false, true, false, null, "Kindle 正在运行开源阅读，请退出后再同步", 0);
            }

            ReadingProgress remoteProg = ReadingProgress.fromJson(bundleResp.json.optJSONObject("progress"));
            boolean localChanged = meta.progressDirty && !meta.localProgress.samePosition(meta.baseProgress);
            boolean remoteChanged = !remoteProg.samePosition(meta.baseProgress);

            String chosen = resolution;
            if (chosen == null) {
                if (localChanged && remoteChanged && !meta.localProgress.samePosition(remoteProg)) {
                    int localPct = meta.computeProgressPct();
                    int remotePct = computePctFor(meta.chapters, remoteProg);
                    String lTitle = titleFor(meta.chapters, meta.localProgress);
                    String rTitle = titleFor(meta.chapters, remoteProg);
                    SyncConflict conflict = new SyncConflict(bookId, meta.name, meta.localProgress, remoteProg, lTitle, rTitle, localPct, remotePct);
                    return new SyncResult(false, false, false, conflict, "两端均有新进度", 0);
                }
                chosen = localChanged ? "local" : "remote";
            }

            boolean applyProgress = "local".equals(chosen) && (localChanged || "local".equals(resolution));
            boolean hasDirtyAnns = meta.annotationsDirty;
            Map<String, Long> timeMap = store.getBookReadingTime(dev.deviceId, bookId);
            boolean hasDirtyTime = store.hasDirtyReadingTime(dev.deviceId, bookId);

            if (!applyProgress && !hasDirtyAnns && !hasDirtyTime) {
                // Only pull remote progress & annotations down to local.
                List<ReaderAnnotation> remoteAnns = parseAnnotations(bundleResp.json.optJSONArray("annotations"));
                ReadingProgress finalProg = "remote".equals(chosen) ? remoteProg : meta.localProgress;
                CachedBookMeta updated = new CachedBookMeta(
                        meta.bookId, meta.name, meta.author, meta.format, meta.fileName,
                        meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                        finalProg, finalProg, remoteProg,
                        false, false, System.currentTimeMillis() / 1000L, meta.cachedAt
                );
                store.saveBookMeta(dev.deviceId, updated);
                store.replaceAnnotations(dev.deviceId, bookId, remoteAnns, false);
                return new SyncResult(true, false, false, null, "已与 Kindle 同步最新进度", 0);
            }

            JSONObject payload = new JSONObject();
            payload.put("bookId", bookId);
            payload.put("clientId", clientId);
            payload.put("applyProgress", applyProgress);
            if (applyProgress) {
                payload.put("progress", meta.localProgress.toJson());
            }
            if (hasDirtyAnns) {
                JSONArray annArr = new JSONArray();
                for (ReaderAnnotation a : store.getAnnotations(dev.deviceId, bookId)) {
                    annArr.put(a.toJson());
                }
                payload.put("annotations", annArr);
            }
            if (hasDirtyTime && !timeMap.isEmpty()) {
                JSONObject tmObj = new JSONObject();
                for (Map.Entry<String, Long> e : timeMap.entrySet()) {
                    tmObj.put(e.getKey(), e.getValue());
                }
                payload.put("readingTime", tmObj);
            }

            HttpJsonResp syncResp = postJson(dev.ip, dev.port, "/api/reader/sync", token, payload, 4000, 12000);
            if (syncResp.code == 401) {
                return new SyncResult(false, false, true, null, "需要重新验证 Kindle", 0);
            }
            if (syncResp.code == 409 && syncResp.json != null && "legado_running".equals(syncResp.json.optString("code"))) {
                return new SyncResult(false, true, false, null, syncResp.json.optString("error", "开源阅读运行中，请先退出"), 0);
            }
            if (syncResp.code != 200 || syncResp.json == null || !syncResp.json.optBoolean("ok", false)) {
                String err = syncResp.json != null ? syncResp.json.optString("error", "同步失败") : "同步失败（HTTP " + syncResp.code + "）";
                return new SyncResult(false, false, false, null, err, 0);
            }

            ReadingProgress mergedProg = ReadingProgress.fromJson(syncResp.json.optJSONObject("progress"));
            List<ReaderAnnotation> mergedAnns = parseAnnotations(syncResp.json.optJSONArray("annotations"));
            long deltaSec = syncResp.json.optLong("readingTimeDeltaSec", 0);

            CachedBookMeta updated = new CachedBookMeta(
                    meta.bookId, meta.name, meta.author, meta.format, meta.fileName,
                    meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                    mergedProg, mergedProg, mergedProg,
                    false, false, System.currentTimeMillis() / 1000L, meta.cachedAt
            );
            store.saveBookMeta(dev.deviceId, updated);
            store.replaceAnnotations(dev.deviceId, bookId, mergedAnns, false);
            if (hasDirtyTime) {
                store.clearReadingTimeDirty(dev.deviceId, bookId);
            }
            return new SyncResult(true, false, false, null, "已与 Kindle 同步", deltaSec);
        } catch (Throwable e) {
            String msg = e.getMessage() != null && !e.getMessage().isEmpty() ? e.getMessage() : e.getClass().getSimpleName();
            return new SyncResult(false, false, false, null, "同步出错：" + msg, 0);
        }
    }

    public List<SyncResult> syncAllPending(DiscoveredDevice dev, String token) {
        List<SyncResult> results = new ArrayList<>();
        if (dev == null) return results;
        for (String bookId : store.listPendingSyncBookIds(dev.deviceId)) {
            results.add(syncBookWithKindle(dev, token, bookId, null));
        }
        return results;
    }

    private void saveFontsFromBundle(JSONArray arr) {
        if (arr == null) return;
        List<CachedFont> fonts = new ArrayList<>();
        for (int i = 0; i < arr.length(); i++) {
            JSONObject o = arr.optJSONObject(i);
            if (o == null) continue;
            String name = o.optString("name", "");
            if (name.isEmpty()) continue;
            fonts.add(new CachedFont(
                    name,
                    o.optString("displayName", name),
                    o.optLong("size", 0),
                    o.optLong("modTime", 0),
                    store.getFontFile(name) != null
            ));
        }
        if (!fonts.isEmpty()) {
            store.saveFontIndex(fonts);
        }
    }

    private static int computePctFor(List<ChapterEntry> chapters, ReadingProgress p) {
        if (p != null && p.finished) return 100;
        if (chapters == null || chapters.isEmpty() || p == null) return 0;
        int idx = Math.max(0, Math.min(chapters.size() - 1, p.chapterIndex));
        return Math.max(0, Math.min(100, ((idx + 1) * 100) / chapters.size()));
    }

    private static String titleFor(List<ChapterEntry> chapters, ReadingProgress p) {
        if (chapters == null || chapters.isEmpty() || p == null) return "";
        int idx = Math.max(0, Math.min(chapters.size() - 1, p.chapterIndex));
        return chapters.get(idx).title;
    }

    private static List<ChapterEntry> parseChapters(JSONArray arr) {
        List<ChapterEntry> out = new ArrayList<>();
        if (arr == null) return out;
        for (int i = 0; i < arr.length(); i++) {
            out.add(ChapterEntry.fromJson(arr.optJSONObject(i), i));
        }
        return out;
    }

    private static List<ReaderAnnotation> parseAnnotations(JSONArray arr) {
        List<ReaderAnnotation> out = new ArrayList<>();
        if (arr == null) return out;
        for (int i = 0; i < arr.length(); i++) {
            ReaderAnnotation a = ReaderAnnotation.fromJson(arr.optJSONObject(i));
            if (a != null) out.add(a);
        }
        return out;
    }

    private static final class HttpJsonResp {
        final int code;
        final JSONObject json;

        HttpJsonResp(int code, JSONObject json) {
            this.code = code;
            this.json = json;
        }
    }

    private HttpJsonResp getJson(String ip, int port, String path, String token, int connectMs, int readMs) throws IOException {
        HttpURLConnection conn = openConn("http://" + ip.trim() + ":" + port + path, "GET", connectMs, readMs, token);
        try {
            int code = conn.getResponseCode();
            InputStream in = code >= 200 && code < 400 ? conn.getInputStream() : conn.getErrorStream();
            String body = readStream(in);
            return new HttpJsonResp(code, safeJson(body));
        } finally {
            conn.disconnect();
        }
    }

    private HttpJsonResp postJson(String ip, int port, String path, String token, JSONObject payload, int connectMs, int readMs) throws IOException {
        HttpURLConnection conn = openConn("http://" + ip.trim() + ":" + port + path, "POST", connectMs, readMs, token);
        conn.setDoOutput(true);
        conn.setRequestProperty("Content-Type", "application/json; charset=utf-8");
        try (OutputStream os = new BufferedOutputStream(conn.getOutputStream())) {
            os.write(payload.toString().getBytes(StandardCharsets.UTF_8));
        }
        try {
            int code = conn.getResponseCode();
            InputStream in = code >= 200 && code < 400 ? conn.getInputStream() : conn.getErrorStream();
            String body = readStream(in);
            return new HttpJsonResp(code, safeJson(body));
        } finally {
            conn.disconnect();
        }
    }

    private int downloadFile(String ip, int port, String path, String token, String ifNoneMatch, File target) throws IOException {
        HttpURLConnection conn = openConn("http://" + ip.trim() + ":" + port + path, "GET", 4000, 60000, token);
        if (ifNoneMatch != null && !ifNoneMatch.isEmpty()) {
            conn.setRequestProperty("If-None-Match", ifNoneMatch);
        }
        try {
            int code = conn.getResponseCode();
            if (code != 200) return code;
            File parent = target.getParentFile();
            if (parent != null && !parent.exists()) parent.mkdirs();
            File tmp = new File(parent, "." + target.getName() + ".dl." + System.nanoTime());
            try (InputStream is = conn.getInputStream();
                 FileOutputStream fos = new FileOutputStream(tmp)) {
                byte[] buf = new byte[16384];
                int n;
                while ((n = is.read(buf)) != -1) {
                    fos.write(buf, 0, n);
                }
                fos.getFD().sync();
            } catch (IOException e) {
                tmp.delete();
                throw e;
            }
            if (target.exists()) target.delete();
            if (!tmp.renameTo(target)) {
                tmp.delete();
                throw new IOException("保存下载文件失败");
            }
            return 200;
        } finally {
            conn.disconnect();
        }
    }

    private HttpURLConnection openConn(String urlStr, String method, int connectMs, int readMs, String clientToken) throws IOException {
        HttpURLConnection conn = (HttpURLConnection) new URL(urlStr).openConnection();
        conn.setRequestMethod(method);
        conn.setConnectTimeout(connectMs);
        conn.setReadTimeout(readMs);
        conn.setUseCaches(false);
        conn.setRequestProperty("User-Agent", KindleBoxApi.USER_AGENT_TAG);
        conn.setRequestProperty("X-LegadoBox-Client-Key", clientId);
        String cleanName = clientName != null ? clientName.trim() : "";
        if (!cleanName.isEmpty()) {
            String encodedName = URLEncoder.encode(cleanName, StandardCharsets.UTF_8.name()).replace("+", "%20");
            conn.setRequestProperty("X-LegadoBox-Client-Name", encodedName);
        }
        if (clientToken != null && !clientToken.trim().isEmpty()) {
            conn.setRequestProperty("Authorization", "Bearer " + clientToken.trim());
        }
        return conn;
    }

    private static String readStream(InputStream in) throws IOException {
        if (in == null) return "";
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        byte[] buf = new byte[4096];
        int n;
        while ((n = in.read(buf)) != -1) bos.write(buf, 0, n);
        return new String(bos.toByteArray(), StandardCharsets.UTF_8);
    }

    private static JSONObject safeJson(String body) {
        try {
            if (body != null && !body.trim().isEmpty()) return new JSONObject(body);
        } catch (Exception ignored) {
        }
        return new JSONObject();
    }
}
