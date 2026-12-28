package cn.legadobox.companion.reader;

import cn.legadobox.companion.model.DeviceModels;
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
import java.io.DataInputStream;
import java.io.EOFException;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InterruptedIOException;
import java.io.OutputStream;
import java.net.ConnectException;
import java.net.HttpURLConnection;
import java.net.NoRouteToHostException;
import java.net.ProtocolException;
import java.net.SocketException;
import java.net.SocketTimeoutException;
import java.net.URL;
import java.net.URLEncoder;
import java.net.UnknownHostException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.function.Consumer;
import org.json.JSONArray;
import org.json.JSONObject;

public final class ReaderSyncManager {
    private static final long AUTO_PRECACHE_MAX_BYTES = 100L * 1024L * 1024L;
    private static final long SUPERSEDED_REMOTE_TTL_SEC = 24L * 3600L;
    private static final ConcurrentHashMap<String, Object> BOOK_SYNC_LOCKS = new ConcurrentHashMap<>();
    private static final long[] DEFAULT_RETRY_DELAYS_MS = new long[]{650L, 1100L};

    private final LocalLibraryStore store;
    private final String clientId;
    private final String clientName;
    private volatile long[] busyRetryDelaysMs = DEFAULT_RETRY_DELAYS_MS;

    public ReaderSyncManager(LocalLibraryStore store, String clientId, String clientName) {
        this.store = store;
        this.clientId = clientId != null && !clientId.trim().isEmpty() ? clientId.trim() : "android-reader";
        this.clientName = clientName != null ? clientName : "Android";
    }

    static Object lockForBook(String deviceId, String bookId) {
        String key = (deviceId != null ? deviceId.trim() : "") + "|" + (bookId != null ? bookId.trim() : "");
        Object existing = BOOK_SYNC_LOCKS.get(key);
        if (existing != null) return existing;
        Object created = new Object();
        Object prev = BOOK_SYNC_LOCKS.putIfAbsent(key, created);
        return prev != null ? prev : created;
    }

    public void setBusyRetryDelaysMs(long... delaysMs) {
        this.busyRetryDelaysMs = delaysMs != null ? delaysMs : new long[0];
    }

    private static boolean isBusyConflict(HttpJsonResp resp) {
        if (resp == null || resp.code != 409) return false;
        return resp.json == null || !"legado_running".equals(resp.json.optString("code"));
    }

    public static final class CacheResult {
        public final boolean ok;
        public final boolean needsAuth;
        public final String error;
        public final CachedBookMeta meta;
        final boolean pauseQueue;

        public CacheResult(boolean ok, boolean needsAuth, String error, CachedBookMeta meta) {
            this(ok, needsAuth, error, meta, needsAuth);
        }

        private CacheResult(boolean ok, boolean needsAuth, String error, CachedBookMeta meta, boolean pauseQueue) {
            this.pauseQueue = pauseQueue;
            this.ok = ok;
            this.needsAuth = needsAuth;
            this.error = error != null ? error : "";
            this.meta = meta;
        }
    }

    public static boolean isNetworkUnreachable(Throwable e) {
        if (e == null) return false;
        Throwable cur = e;
        int depth = 0;
        while (cur != null && depth++ < 6) {
            if (cur instanceof ConnectException
                    || cur instanceof SocketTimeoutException
                    || cur instanceof UnknownHostException
                    || cur instanceof NoRouteToHostException
                    || cur instanceof SocketException
                    || cur instanceof EOFException
                    || cur instanceof InterruptedIOException
                    || cur instanceof ProtocolException) {
                return true;
            }
            String m = cur.getMessage();
            if (m != null) {
                String low = m.toLowerCase(java.util.Locale.ROOT);
                if (low.contains("failed to connect")
                        || low.contains("timed out")
                        || low.contains("timeout")
                        || low.contains("ehostunreach")
                        || low.contains("enetunreach")
                        || low.contains("econnrefused")
                        || low.contains("econnreset")
                        || low.contains("network is unreachable")
                        || low.contains("connection refused")
                        || low.contains("unexpected end of stream")
                        || low.contains("broken pipe")
                        || low.contains("connection reset")
                        || low.contains("stream was reset")
                        || low.contains("software caused connection abort")
                        || low.contains("network is down")
                        || low.contains("socket closed")) {
                    return true;
                }
            }
            cur = cur.getCause();
        }
        return false;
    }

    public static String formatFriendlyError(Throwable e) {
        if (isNetworkUnreachable(e)) {
            return "Kindle 当前离线，进度已暂存本地";
        }
        String msg = e != null && e.getMessage() != null ? e.getMessage().trim() : "";
        if (msg.isEmpty() || msg.matches(".*\\b\\d{1,3}(?:\\.\\d{1,3}){3}\\b.*")) {
            return "同步暂时失败，进度已保存在本地";
        }
        return "同步出错：" + msg;
    }

    public CacheResult cacheBookFromKindle(DiscoveredDevice dev, String token, String bookId) {
        if (dev == null || dev.ip == null || dev.ip.trim().isEmpty()) {
            return new CacheResult(false, false, "设备未连接", null);
        }
        synchronized (lockForBook(dev.deviceId, bookId)) {
            String version = dev.version == null ? "" : dev.version.trim();
            // Some pre-release builds backported the reader routes. Probe those
            // and unknown versions with the actual request, never a second ping.
            if (version.matches("[vV]?[0-9]+[.][0-9]+[.][0-9]+")
                    && DeviceModels.compareSemver(version, "5.1.0") < 0) {
                logBundle(version, 0, null, "unsupported");
                return new CacheResult(false, false, "请将 LegadoBox Kindle 版升级至 5.1.0 或更高版本", null, true);
            }

            if (bookId == null || bookId.trim().isEmpty())
                return new CacheResult(false, false, "书架已变化，请刷新", null);
            for (int attempt = 0; ; attempt++) {
                if (cancelled || Thread.currentThread().isInterrupted()) return cancelledCache();
                HttpJsonResp resp = null;
                BundleProblem problem;
                try {
                    String encId = URLEncoder.encode(bookId, StandardCharsets.UTF_8.name());
                    resp = getJson(dev.ip, dev.port, "/api/reader/bundle?id=" + encId, token, 4000, 12000);
                    problem = bundleProblem(resp);
                } catch (IOException e) {
                    problem = new BundleProblem("网络连接异常，请检查与 Kindle 的连接", CacheAction.RETRY_THEN_PAUSE);
                }
                if (cancelled) return cancelledCache();
                if (problem == null) return cacheBookLocked(dev, token, bookId, resp);
                logBundle(version, attempt + 1, resp, problem.action.name());
                // Only the foreground shelf registers an observer. Never replay
                // the file transfer, writes, background sync or automatic precache.
                if (problem.action != CacheAction.RETRY_THEN_PAUSE || transfer == null || attempt >= DEFAULT_RETRY_DELAYS_MS.length) {
                    return new CacheResult(false, resp != null && resp.code == 401, problem.message, null,
                            problem.action != CacheAction.SKIP_BOOK);
                }
                try {
                    if (cancelSignal.await(DEFAULT_RETRY_DELAYS_MS[attempt], TimeUnit.MILLISECONDS))
                        return cancelledCache();
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                    return cancelledCache();
                }
            }
        }
    }

    private static CacheResult cancelledCache() {
        return new CacheResult(false, false, "缓存已取消", null);
    }

    private enum CacheAction { SKIP_BOOK, PAUSE, RETRY_THEN_PAUSE }

    private static final class BundleProblem {
        final String message;
        final CacheAction action;

        BundleProblem(String message, CacheAction action) {
            this.message = message;
            this.action = action;
        }
    }

    private static BundleProblem bundleProblem(HttpJsonResp resp) {
        int code = resp.code;
        if (code == 401) return new BundleProblem("需要重新验证 Kindle", CacheAction.PAUSE);
        if (code == 200 && resp.json.optBoolean("ok")) {
            if (resp.json.optJSONObject("book") != null && resp.json.optLong("fileSize") > 0
                    && !resp.json.optString("format").isEmpty()) return null;
            return new BundleProblem("Kindle 返回的书籍信息不完整", CacheAction.RETRY_THEN_PAUSE);
        }
        String reason = resp.json.optString("error", "").trim();
        // A JSON 404 identifies a missing book. Go's unregistered route is plain text.
        if (code == 404 && !resp.parsed)
            return new BundleProblem("未找到缓存接口，请检查 LegadoBox Kindle 版是否已更新", CacheAction.PAUSE);
        if (code == 408 || code == 429 || code == 502 || code == 503 || code == 504
                || (code == 500 && reason.isEmpty()))
            return new BundleProblem("Kindle 服务暂不可用（HTTP " + code + "）", CacheAction.RETRY_THEN_PAUSE);
        if (!reason.isEmpty()) return new BundleProblem(reason, CacheAction.SKIP_BOOK);
        if (code != 200) return new BundleProblem("书籍信息请求失败（HTTP " + code + "）",
                code == 422 || code == 404 ? CacheAction.SKIP_BOOK : CacheAction.PAUSE);
        if (resp.bytes == 0) return new BundleProblem("Kindle 返回的书籍信息为空", CacheAction.RETRY_THEN_PAUSE);
        if (!resp.parsed) return new BundleProblem("无法解析 Kindle 返回的书籍信息", CacheAction.RETRY_THEN_PAUSE);
        return new BundleProblem("Kindle 返回的书籍信息不完整", CacheAction.RETRY_THEN_PAUSE);
    }

    private void logBundle(String version, int attempt, HttpJsonResp resp, String reason) {
        if (diagnostics == null) return;
        String safeVersion = version.matches("[vV]?[0-9]+[.][0-9]+[.][0-9]+([-+][a-zA-Z0-9._-]{1,48})?") ? version : "unknown";
        String mime = resp == null || resp.type == null ? "" : resp.type.split(";", 2)[0].trim();
        if (!mime.matches("[A-Za-z0-9.+-]{1,32}/[A-Za-z0-9.+-]{1,48}")) mime = "unknown";
        diagnostics.accept("bundle kindle=" + safeVersion + " attempt=" + attempt + " " + reason
                + (resp == null ? " noResponse" : " http=" + resp.code + " type=" + mime
                + " bytes=" + resp.bytes + " json=" + resp.parsed));
    }

    private CacheResult cacheBookLocked(DiscoveredDevice dev, String token, String bookId, HttpJsonResp resp) {
        try {
            String encId = URLEncoder.encode(bookId, StandardCharsets.UTF_8.name());
            long observedAt = System.currentTimeMillis();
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
            long remoteSec = resp.json.optLong("bookTotalReadingSec", existing != null ? existing.remoteReadingSec : 0L);
            File targetFile = store.getBookFile(dev.deviceId, bookId, format);
            String prevEtag = (existing != null && fileName.equals(existing.fileName) && targetFile.isFile() && targetFile.length() == fileSize && fileSize > 0) ? existing.fileEtag : "";

            if (existing != null && "txt".equalsIgnoreCase(existing.format)
                    && (!TxtIndexRecovery.same(existing.chapters, chapters)
                        || (existing.chapters.isEmpty() && (existing.progressDirty || existing.annotationsDirty)))) {
                if (chapters.isEmpty()) throw new IOException(TxtIndexRecovery.NO_INDEX);
                File staged = File.createTempFile("txt-index", ".part", targetFile.getParentFile());
                try {
                    int code = downloadFile(dev.ip, dev.port, "/api/reader/file?id=" + encId, token, prevEtag, staged);
                    if (code == 401) return new CacheResult(false, true, "需要重新验证 Kindle", null);
                    if (code != 200 && code != 304) throw new IOException("获取 TXT 正文失败");
                    if (code == 304 && (prevEtag.isEmpty() || !prevEtag.equals(fileEtag)))
                        throw new IOException(TxtIndexRecovery.DIFFERENT);
                    CachedBookMeta restored = TxtIndexRecovery.recover(store, dev.deviceId, existing,
                            resp.json, code == 304 ? null : staged);
                    return new CacheResult(true, false, "", restored);
                } finally {
                    staged.delete();
                }
            }

            int dlCode = downloadFile(dev.ip, dev.port, "/api/reader/file?id=" + encId, token, prevEtag, targetFile);
            if (dlCode == 401) return new CacheResult(false, true, "需要重新验证 Kindle", null);
            if (dlCode != 200 && dlCode != 304) {
                return new CacheResult(false, false, "下载书籍文件失败（HTTP " + dlCode + "）", null);
            }

            CachedBookMeta meta;
            synchronized (store) {
                existing = store.getBookMeta(dev.deviceId, bookId);
                ReadingProgress baseProg = existing != null && existing.progressDirty ? existing.baseProgress : remoteProg;
                ReadingProgress localProg = existing != null && existing.progressDirty ? existing.localProgress : remoteProg;
                boolean preserve = existing != null && store.dualEnabled(dev.deviceId);
                if (preserve) {
                    baseProg=existing.baseProgress;
                    localProg=existing.localProgress;
                    remoteSec=existing.remoteReadingSec;
                }
                boolean progDirty = existing != null && existing.progressDirty;
                boolean annDirty = existing != null && existing.annotationsDirty;

                long now = System.currentTimeMillis() / 1000L;
                meta = new CachedBookMeta(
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
                        existing != null && existing.cachedAt > 0 ? existing.cachedAt : now,
                        existing != null ? existing.supersededRemote : null,
                        existing != null ? existing.supersededAt : 0L,
                        remoteSec,
                        existing != null ? existing.lastOpenedAt : 0L,
                        progDirty ? existing.shelfStamp : ShelfProgress.Stamp.observed(bookObj, observedAt)
                );
                store.saveBookMeta(dev.deviceId, meta);
                if (!annDirty && !preserve) {
                    store.replaceAnnotations(dev.deviceId, bookId, remoteAnns, false);
                }
            }
            String coverFile = bookObj != null ? bookObj.optString("coverFile", "") : "";
            cacheCoverForBook(
                    dev, token, bookId,
                    coverFile,
                    bookObj != null && bookObj.optBoolean("hasCover", false),
                    format,
                    !coverFile.trim().isEmpty()
            );
            return new CacheResult(true, false, "", meta);
        } catch (Throwable e) {
            if (isNetworkUnreachable(e)) {
                return new CacheResult(false, false, "Kindle 当前离线或未在同一 Wi-Fi，暂无法缓存书籍", null);
            }
            String msg = e.getMessage() != null && !e.getMessage().isEmpty() ? e.getMessage() : e.getClass().getSimpleName();
            if (msg.matches(".*\\b\\d{1,3}(?:\\.\\d{1,3}){3}\\b.*")) {
                return new CacheResult(false, false, "缓存失败，请确认 Kindle 在线后重试", null);
            }
            return new CacheResult(false, false, "缓存失败：" + msg, null);
        }
    }

    public void autoPrecacheRecentBook(DiscoveredDevice dev, String token, String recentBookId) {
        if (dev == null || recentBookId == null || recentBookId.trim().isEmpty()) return;
        synchronized (lockForBook(dev.deviceId, recentBookId)) {
            autoPrecacheLocked(dev, token, recentBookId, true);
        }
    }

    public void refreshCachedRecentBook(DiscoveredDevice dev, String token, String recentBookId) {
        synchronized (lockForBook(dev.deviceId, recentBookId)) {
            if (store.getBookFileIfPresent(dev.deviceId, recentBookId) == null) return;
            autoPrecacheLocked(dev, token, recentBookId, false);
        }
    }

    private void autoPrecacheLocked(DiscoveredDevice dev, String token, String recentBookId, boolean download) {
        try {
            String encId = URLEncoder.encode(recentBookId, StandardCharsets.UTF_8.name());
            HttpJsonResp resp = getJson(dev.ip, dev.port, "/api/reader/bundle?id=" + encId, token, 3000, 8000);
            if (resp.code != 200 || resp.json == null || !resp.json.optBoolean("ok", false)) return;
            long fileSize = resp.json.optLong("fileSize", 0);
            if (fileSize <= 0 || fileSize > AUTO_PRECACHE_MAX_BYTES) return;
            CachedBookMeta existing = store.getBookMeta(dev.deviceId, recentBookId);
            String remoteEtag = resp.json.optString("fileEtag", "");
            File existingFile = store.getBookFileIfPresent(dev.deviceId, recentBookId);
            if (existing != null && existingFile != null && existingFile.length() == fileSize && resp.json.optString("fileName").equals(existing.fileName) && remoteEtag.equals(existing.fileEtag)) {
                // An unchanged file can acquire a new index. Never silently reinterpret saved offsets.
                if (TxtIndexRecovery.missing(existing) || TxtIndexRecovery.changed(existing, resp.json)) return;
                // Book file unchanged; if local is clean, silently refresh remote progress & annotations.
                synchronized (store) {
                    existing = store.getBookMeta(dev.deviceId, recentBookId);
                    if (existing == null) return;
                    if (!existing.progressDirty && !existing.annotationsDirty && !store.dualEnabled(dev.deviceId)) {
                        ReadingProgress remoteProg = ReadingProgress.fromJson(resp.json.optJSONObject("progress"));
                        List<ReaderAnnotation> remoteAnns = parseAnnotations(resp.json.optJSONArray("annotations"));
                        boolean sameRemote = existing.remoteProgress != null && remoteProg.samePosition(existing.remoteProgress);
                        ReadingProgress nextSr = sameRemote ? existing.supersededRemote : null;
                        long nextSrAt = sameRemote ? existing.supersededAt : 0L;
                        long remoteSec = resp.json.optLong("bookTotalReadingSec", existing.remoteReadingSec);
                        CachedBookMeta refreshed = new CachedBookMeta(
                                existing.bookId, existing.name, existing.author, existing.format, existing.fileName,
                                existing.fileSize, existing.fileEtag, existing.hasCover,
                                parseChapters(resp.json.optJSONArray("chapters")),
                                remoteProg, remoteProg, remoteProg,
                                false, false, System.currentTimeMillis() / 1000L, existing.cachedAt,
                                nextSr, nextSrAt, remoteSec, existing.lastOpenedAt,
                                ShelfProgress.Stamp.observed(resp.json.optJSONObject("book"), System.currentTimeMillis())
                        );
                        store.saveBookMeta(dev.deviceId, refreshed);
                        store.replaceAnnotations(dev.deviceId, recentBookId, remoteAnns, false);
                    }
                }
                JSONObject bookObj = resp.json.optJSONObject("book");
                String coverFile = bookObj != null ? bookObj.optString("coverFile", "") : "";
                if (store.getCoverFile(dev.deviceId, recentBookId) == null || !coverFile.trim().isEmpty()) {
                    cacheCoverForBook(
                            dev, token, recentBookId,
                            coverFile,
                            bookObj != null && bookObj.optBoolean("hasCover", false),
                            existing.format,
                            !coverFile.trim().isEmpty()
                    );
                }
                return;
            }
            if (download) cacheBookLocked(dev, token, recentBookId, resp);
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
        return syncBookWithKindle(dev, token, bookId, resolution, false);
    }

    public SyncResult syncBookWithKindle(DiscoveredDevice dev, String token, String bookId, String resolution, boolean pushOnly) {
        return syncReader(dev==null?"":dev.deviceId,dev,token,bookId,resolution,pushOnly);
    }

    void backfillHistory(String device, JSONObject cfg) throws IOException {
        try {
            PhoneHistory.backfill(store,device,clientId,cfg,new ReaderDav(cfg));
        } catch (Exception e) {
            throw new IOException("手机阅读时长未补齐，请刷新书架重试",e);
        }
    }

    public SyncResult syncReader(String device, DiscoveredDevice dev,String token,String bookId,String resolution,boolean pushOnly) {
        synchronized (lockForBook(device, bookId)) {
            try {
                JSONObject cfg=store.vault==null?null:store.vault.syncConfig(device);
                if (cfg!=null) {
                    return new DualReaderSync(this::shelfRequest,store,device,bookId,clientId,clientName,resolution,cfg,new ReaderDav(cfg))
                            .run(dev,token);
                }
            } catch (TxtIndexRecovery.IndexProblem e) {
                return new SyncResult(false, false, false, null, e.getMessage(), 0);
            } catch (Exception e) {
                SyncResult failed = new SyncResult(false,false,false,null,"同步未完成，请核对书籍和 WebDAV 配置，记录已保留",0);
                failed.cloudConnectionFailed = true;
                return failed;
            }
            if (dev == null || dev.ip == null || dev.ip.trim().isEmpty()) {
                return new SyncResult(false, false, false, null, "Kindle 当前离线，进度已暂存本地", 0, true);
            }
            try {
                return syncBookWithKindleLocked(dev, token, bookId, resolution, pushOnly);
            } catch (IllegalStateException e) {
                return new SyncResult(false, false, false, null, e.getMessage(), 0);
            }
        }
    }

    private SyncResult syncBookWithKindleLocked(DiscoveredDevice dev, String token, String bookId, String resolution, boolean pushOnly) {
        LocalLibraryStore.SyncSnapshot snapshot = store.snapshot(dev.deviceId, bookId);
        CachedBookMeta meta = snapshot.meta;
        if (meta == null) {
            return new SyncResult(false, false, false, null, "本地未找到该书缓存", 0);
        }
        // A deliberate look back is private until the reader explicitly
        // approves replacing the synced location. Notes and time still sync.
        boolean held = meta.progressDirty && meta.localProgress.localOnly && resolution == null;
        if (held) pushOnly = true;
        boolean hasDirtyTime = snapshot.seconds != null;
        boolean localHasDirtyPos = !held && meta.progressDirty && !meta.localProgress.samePosition(meta.baseProgress);
        if (pushOnly && !localHasDirtyPos && !meta.annotationsDirty && !hasDirtyTime) {
            return new SyncResult(true, false, false, null, "", 0);
        }
        try {
            String encId = URLEncoder.encode(bookId, StandardCharsets.UTF_8.name());
            HttpJsonResp bundleResp = getJson(dev.ip, dev.port, "/api/reader/bundle?id=" + encId, token, 2500, 8000);
            if (bundleResp.code == 401) {
                return new SyncResult(false, false, true, null, "需要重新验证 Kindle", 0);
            }
            if (bundleResp.code != 200 || bundleResp.json == null || !bundleResp.json.optBoolean("ok", false)) {
                String err = bundleResp.json != null ? bundleResp.json.optString("error", "拉取 Kindle 进度失败") : "拉取失败";
                return new SyncResult(false, false, false, null, err, 0);
            }

            boolean legacyMarks = resolution == null && meta.supersededRemote == null
                    && TxtIndexRecovery.legacyMarksOnly(snapshot, bundleResp.json);
            if (!legacyMarks && TxtIndexRecovery.reconcile(store, dev.deviceId, meta, bundleResp.json)) {
                snapshot = store.snapshot(dev.deviceId, bookId);
                meta = snapshot.meta;
                held = meta.progressDirty && meta.localProgress.localOnly && resolution == null;
                if (held) pushOnly = true;
                localHasDirtyPos = !held && meta.progressDirty && !meta.localProgress.samePosition(meta.baseProgress);
                hasDirtyTime = snapshot.seconds != null;
            }
            long observedAt = System.currentTimeMillis();
            JSONObject remoteBook = bundleResp.json.optJSONObject("book");
            final boolean legadoRunning = bundleResp.json.optBoolean("legadoRunning", false);
            long bundleRemoteSec = bundleResp.json.optLong("bookTotalReadingSec", meta.remoteReadingSec);
            long nowSec = System.currentTimeMillis() / 1000L;

            ReadingProgress remoteProg = ReadingProgress.fromJson(bundleResp.json.optJSONObject("progress"));
            boolean validSuperseded = meta.supersededRemote != null
                    && (meta.supersededAt <= 0 || nowSec - meta.supersededAt <= SUPERSEDED_REMOTE_TTL_SEC);
            boolean staleRemoteFlush = !held && validSuperseded
                    && remoteProg.samePosition(meta.supersededRemote)
                    && !meta.localProgress.samePosition(remoteProg);
            boolean localChanged = localHasDirtyPos;
            boolean remoteChanged = !staleRemoteFlush && !remoteProg.samePosition(meta.baseProgress);

            String chosen = resolution;
            if (chosen == null) {
                if (staleRemoteFlush) {
                    // Kindle exited an already-open reading page and flushed back the old position we overrode.
                    chosen = "local";
                } else if (!held && remoteChanged && (localChanged || remoteProg.emptyResetFrom(meta.localProgress))
                        && !meta.localProgress.samePosition(remoteProg)) {
                    File bookFile = store.getBookFileIfPresent(dev.deviceId, bookId);
                    LocalBookEngine.ProgressEstimate localEst = LocalBookEngine.computeWeightedProgress(
                            bookFile, meta.format, meta.chapters, meta.localProgress);
                    LocalBookEngine.ProgressEstimate remoteEst = LocalBookEngine.computeWeightedProgress(
                            bookFile, meta.format, meta.chapters, remoteProg);
                    String lTitle = titleFor(meta.chapters, meta.localProgress);
                    String rTitle = titleFor(meta.chapters, remoteProg);
                    SyncConflict conflict = new SyncConflict(
                            bookId, meta.name, meta.localProgress, remoteProg,
                            lTitle, rTitle, localEst.bookPct, remoteEst.bookPct,
                            localEst.chapterPct, remoteEst.chapterPct);
                    return new SyncResult(false, false, false, conflict, "两端均有新进度", 0);
                } else {
                    chosen = localChanged ? "local" : "remote";
                }
            }

            boolean applyProgress = "local".equals(chosen) && (localChanged || staleRemoteFlush || "local".equals(resolution));
            boolean hasDirtyAnns = meta.annotationsDirty;
            Map<String, Long> timeMap = snapshot.seconds;

            if (!applyProgress && !hasDirtyAnns && !hasDirtyTime) {
                if (pushOnly) {
                    return new SyncResult(true, legadoRunning, false, null, "", 0);
                }
                // Only pull remote progress & annotations down to local (safe even while kindle-legado is running).
                ReadingProgress finalProg = "remote".equals(chosen) ? remoteProg : meta.localProgress;
                ReadingProgress nextSuperseded = null;
                long nextSupersededAt = 0L;
                if ("remote".equals(chosen) && remoteChanged) {
                    nextSuperseded = null;
                    nextSupersededAt = 0L;
                } else if (validSuperseded && legadoRunning) {
                    nextSuperseded = meta.supersededRemote;
                    nextSupersededAt = meta.supersededAt;
                }
                CachedBookMeta updated = new CachedBookMeta(
                        meta.bookId, meta.name, meta.author, meta.format, meta.fileName,
                        meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                        finalProg, finalProg, remoteProg,
                        false, false, nowSec, meta.cachedAt,
                        nextSuperseded, nextSupersededAt, bundleRemoteSec, meta.lastOpenedAt,
                        ShelfProgress.Stamp.synced(finalProg, remoteProg, remoteBook, observedAt)
                );
                List<ReaderAnnotation> remoteAnns = parseAnnotations(bundleResp.json.optJSONArray("annotations"));
                if (store.commitSync(dev.deviceId, snapshot, updated, remoteAnns)) return pendingResult(legadoRunning, 0);
                return new SyncResult(true, legadoRunning, false, null, "已更新到 Kindle 最新进度", 0);
            }

            JSONObject payload = new JSONObject();
            payload.put("bookId", bookId);
            payload.put("clientId", clientId);
            payload.put("clientName", clientName);
            payload.put("applyProgress", applyProgress);
            payload.put("readerRevision", bundleResp.json.optString("readerRevision"));
            if (applyProgress) {
                payload.put("progress", meta.localProgress.toJson());
            }
            if (hasDirtyAnns) {
                JSONArray annArr = new JSONArray();
                ReaderAnchors anchors = new ReaderAnchors(store, dev.deviceId, meta);
                for (ReaderAnnotation a : snapshot.annotations) {
                    if (a.pending) {
                        ReaderAnnotation mark = anchors.mark(a);
                        NativeReaderData.checkMark(mark);
                        annArr.put(mark.toJson());
                    }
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
            long[] delays = busyRetryDelaysMs;
            int attempt = 0;
            while (isBusyConflict(syncResp) && attempt < delays.length) {
                long waitMs = delays[attempt++];
                if (waitMs > 0) {
                    try {
                        Thread.sleep(waitMs);
                    } catch (InterruptedException ie) {
                        Thread.currentThread().interrupt();
                        break;
                    }
                }
                syncResp = postJson(dev.ip, dev.port, "/api/reader/sync", token, payload, 4000, 12000);
            }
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

            boolean respLegadoRunning = syncResp.json.optBoolean("legadoRunning", legadoRunning);
            ReadingProgress mergedProg = ReadingProgress.fromJson(syncResp.json.optJSONObject("progress"));
            List<ReaderAnnotation> mergedAnns = parseAnnotations(syncResp.json.optJSONArray("annotations"));
            long deltaSec = syncResp.json.optLong("readingTimeDeltaSec", 0);
            long syncRemoteSec = syncResp.json.optLong("bookTotalReadingSec", bundleRemoteSec);

            if (pushOnly && !applyProgress) {
                // Exit sync pushed annotations/readingTime only; never drag localProgress backward to mergedProg.
                CachedBookMeta updated = new CachedBookMeta(
                        meta.bookId, meta.name, meta.author, meta.format, meta.fileName,
                        meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                        meta.baseProgress, meta.localProgress, mergedProg,
                        meta.progressDirty, false, nowSec, meta.cachedAt,
                        meta.supersededRemote, meta.supersededAt, syncRemoteSec, meta.lastOpenedAt,
                        meta.baseProgress.samePosition(remoteProg) && mergedProg.samePosition(remoteProg)
                                ? ShelfProgress.Stamp.observed(remoteBook, observedAt) : meta.shelfStamp
                );
                if (store.commitSync(dev.deviceId, snapshot, updated, hasDirtyAnns ? mergedAnns : null, deltaSec)) {
                    return pendingResult(respLegadoRunning, deltaSec);
                }
                return new SyncResult(true, respLegadoRunning, false, null, "", deltaSec);
            }

            ReadingProgress nextSuperseded = null;
            long nextSupersededAt = 0L;
            if (applyProgress && respLegadoRunning && !remoteProg.samePosition(mergedProg)) {
                nextSuperseded = remoteProg;
                nextSupersededAt = nowSec;
            } else if (staleRemoteFlush && respLegadoRunning) {
                nextSuperseded = meta.supersededRemote;
                nextSupersededAt = nowSec;
            } else if (!applyProgress && "remote".equals(chosen)) {
                nextSuperseded = null;
                nextSupersededAt = 0L;
            } else if (validSuperseded && respLegadoRunning && remoteProg.samePosition(mergedProg)) {
                nextSuperseded = meta.supersededRemote;
                nextSupersededAt = meta.supersededAt;
            }

            CachedBookMeta updated = new CachedBookMeta(
                    meta.bookId, meta.name, meta.author, meta.format, meta.fileName,
                    meta.fileSize, meta.fileEtag, meta.hasCover, meta.chapters,
                    mergedProg, mergedProg, mergedProg,
                    false, false, nowSec, meta.cachedAt,
                    nextSuperseded, nextSupersededAt, syncRemoteSec, meta.lastOpenedAt,
                    ShelfProgress.Stamp.synced(mergedProg, remoteProg, remoteBook, observedAt)
            );
            if (store.commitSync(dev.deviceId, snapshot, updated, mergedAnns, deltaSec)) {
                return pendingResult(respLegadoRunning, deltaSec);
            }
            String okMsg;
            if (staleRemoteFlush && applyProgress) {
                okMsg = "已自动恢复手机进度";
            } else if (respLegadoRunning && applyProgress) {
                okMsg = "已同步，Kindle 退回书架重进生效";
            } else {
                okMsg = "已同步最新进度";
            }
            return new SyncResult(true, respLegadoRunning, false, null, okMsg, deltaSec);
        } catch (Throwable e) {
            return new SyncResult(false, false, false, null, formatFriendlyError(e), 0, isNetworkUnreachable(e));
        }
    }

    private static SyncResult pendingResult(boolean running, long deltaSec) {
        return new SyncResult(true, running, false, null, "本次同步完成，新修改待同步", deltaSec);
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

    private static String titleFor(List<ChapterEntry> chapters, ReadingProgress p) {
        if (chapters == null || chapters.isEmpty() || p == null) return "";
        int idx = Math.max(0, Math.min(chapters.size() - 1, p.chapterIndex));
        return chapters.get(idx).title;
    }

    static List<ChapterEntry> parseChapters(JSONArray arr) {
        List<ChapterEntry> out = new ArrayList<>();
        if (arr == null) return out;
        for (int i = 0; i < arr.length(); i++) {
            out.add(ChapterEntry.fromJson(arr.optJSONObject(i), i));
        }
        return out;
    }

    static List<ReaderAnnotation> parseAnnotations(JSONArray arr) {
        List<ReaderAnnotation> out = new ArrayList<>();
        if (arr == null) return out;
        for (int i = 0; i < arr.length(); i++) {
            ReaderAnnotation a = ReaderAnnotation.fromJson(arr.optJSONObject(i));
            if (a != null) out.add(a);
        }
        return out;
    }

    // The device-home library owns a separate, serial manager. Normal reader
    // sync does not register a download observer or share its cancellation.
    private java.util.function.IntConsumer transfer;
    private volatile HttpURLConnection current;
    private volatile boolean cancelled;

    private final CountDownLatch cancelSignal = new CountDownLatch(1);
    private Consumer<String> diagnostics;

    void observeTransfer(java.util.function.IntConsumer observer, Consumer<String> diagnostics) {
        transfer = observer;
        this.diagnostics = diagnostics;
    }

    void cancelTransfer() {
        cancelled = true;
        cancelSignal.countDown();
        HttpURLConnection c = current;
        if (c != null) java.util.concurrent.ForkJoinPool.commonPool().execute(c::disconnect);
    }

    JSONObject shelfRequest(DiscoveredDevice dev, String token, String path, JSONObject post) throws IOException {
        HttpJsonResp res = post == null ? getJson(dev.ip, dev.port, path, token, 3500, 15000)
                : postJson(dev.ip, dev.port, path, token, post, 3500, 45000);
        if ("/api/reader/sync".equals(path) && (res.code != 200 || !res.json.optBoolean("ok"))) {
            throw new DualReaderSync.LanFailure(res.code, res.json.optString("error"));
        }
        if (res.code == 401) throw new IOException("请先进入设备重新验证");
        if (res.code != 200 || !res.json.optBoolean("ok")) throw new IOException("未能读取 Kindle 数据");
        return res.json;
    }

    private static final class HttpJsonResp {
        final int code;
        final JSONObject json;

        final int bytes;
        final boolean parsed;
        final String type;

        HttpJsonResp(int code, byte[] body, String contentType) {
            this.code = code;
            bytes = body.length;
            type = contentType;
            JSONObject value = null;
            try {
                if (bytes > 0) value = new JSONObject(new String(body, StandardCharsets.UTF_8));
            } catch (org.json.JSONException ignored) {
                // Other sync callers expect an empty object even when parsing fails.
            }
            parsed = value != null;
            json = parsed ? value : new JSONObject();
        }
    }

    private HttpJsonResp getJson(String ip, int port, String path, String token, int connectMs, int readMs) throws IOException {
        HttpURLConnection conn = openConn("http://" + ip.trim() + ":" + port + path, "GET", connectMs, readMs, token);
        try {
            int code = conn.getResponseCode();
            InputStream in = code >= 200 && code < 400 ? conn.getInputStream() : conn.getErrorStream();
            return new HttpJsonResp(code, readStream(in), conn.getHeaderField("Content-Type"));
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
            return new HttpJsonResp(code, readStream(in), conn.getHeaderField("Content-Type"));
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
            long size = conn.getContentLengthLong();
            long written = 0L;
            try (InputStream is = conn.getInputStream();
                 FileOutputStream fos = new FileOutputStream(tmp)) {
                byte[] buf = new byte[16384];
                int n;
                while ((n = is.read(buf)) != -1) {
                    if (cancelled) throw new InterruptedIOException();
                    fos.write(buf, 0, n);
                    written += n;
                    if (transfer != null && size > 0) transfer.accept((int) (written * 100 / size));
                }
                fos.getFD().sync();
            } catch (IOException e) {
                tmp.delete();
                throw e;
            }
            if (cancelled || written == 0 || (size > 0 && written != size)) {
                tmp.delete();
                throw new IOException("下载未完成");
            }
            if (!tmp.renameTo(target)) {
                tmp.delete();
                throw new IOException("保存下载文件失败");
            }
            store.invalidateLibrary();
            return 200;
        } finally {
            conn.disconnect();
        }
    }

    private HttpURLConnection openConn(String urlStr, String method, int connectMs, int readMs, String clientToken) throws IOException {
        HttpURLConnection conn = (HttpURLConnection) new URL(urlStr).openConnection();
        if (cancelled) throw new InterruptedIOException();
        if (transfer != null) {
            current = conn;
            conn.setInstanceFollowRedirects(false);
        }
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

    void cacheCoverForBook(DiscoveredDevice dev, String token, String bookId, String coverFileName,
                                   boolean hasCover, String format, boolean checkSource) {
        try {
            if (store.getCoverFile(dev.deviceId, bookId) != null &&
                    (!checkSource || store.coverSource(dev.deviceId, bookId).equals(coverFileName))) return;
            if (hasCover && coverFileName != null && !coverFileName.trim().isEmpty()) {
                String encCover = URLEncoder.encode(coverFileName.trim(), StandardCharsets.UTF_8.name());
                HttpURLConnection conn = openConn(
                        "http://" + dev.ip.trim() + ":" + dev.port + "/api/shelf/cover?file=" + encCover,
                        "GET", 3500, 10000, token);
                try {
                    int code = conn.getResponseCode();
                    String ct = conn.getContentType();
                    if (code == 200 && ct != null && ct.toLowerCase(java.util.Locale.US).startsWith("image/")) {
                        // User-supplied Kindle covers can be up to 10 MiB. Keep the
                        // smaller budget for automatic book caching.
                        byte[] bytes = readCover(conn, (checkSource ? 10 : 4) * 1024 * 1024);
                        if (bytes != null && bytes.length > 0) {
                            store.saveCoverBytes(dev.deviceId, bookId, bytes, inferCoverExt(ct, coverFileName), coverFileName.trim());
                            return;
                        }
                    }
                } finally {
                    conn.disconnect();
                }
            }
            if ("epub".equalsIgnoreCase(format)) {
                store.ensureLocalCoverFile(dev.deviceId, bookId);
            }
        } catch (Throwable ignored) {
            if ("epub".equalsIgnoreCase(format)) {
                try {
                    store.ensureLocalCoverFile(dev.deviceId, bookId);
                } catch (Throwable ignored2) {
                }
            }
        }
    }

    private static byte[] readCover(HttpURLConnection conn, int maxBytes) throws IOException {
        long size = conn.getContentLengthLong();
        if (size > maxBytes || size == 0) return null;
        if (size > 0) {
            try (DataInputStream in = new DataInputStream(conn.getInputStream())) {
                byte[] data = new byte[(int)size];
                in.readFully(data);
                return data;
            }
        }
        try (InputStream is = conn.getInputStream(); ByteArrayOutputStream bos = new ByteArrayOutputStream()) {
            byte[] buf = new byte[8192];
            int total = 0;
            int n;
            while ((n = is.read(buf)) != -1) {
                total += n;
                if (total > maxBytes) return null;
                bos.write(buf, 0, n);
            }
            return bos.toByteArray();
        }
    }

    private static String inferCoverExt(String contentType, String fileName) {
        String ct = contentType != null ? contentType.toLowerCase(java.util.Locale.US) : "";
        if (ct.contains("png")) return "png";
        if (ct.contains("webp")) return "webp";
        if (ct.contains("gif")) return "gif";
        if (ct.contains("jpeg") || ct.contains("jpg")) return "jpg";
        String fn = fileName != null ? fileName.toLowerCase(java.util.Locale.US) : "";
        if (fn.endsWith(".png")) return "png";
        if (fn.endsWith(".webp")) return "webp";
        if (fn.endsWith(".gif")) return "gif";
        return "jpg";
    }

    private static byte[] readStream(InputStream in) throws IOException {
        if (in == null) return new byte[0];
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        byte[] buf = new byte[4096];
        int n;
        while ((n = in.read(buf)) != -1) bos.write(buf, 0, n);
        return bos.toByteArray();
    }
}
