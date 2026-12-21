package cn.legadobox.companion.install;

import android.app.PendingIntent;
import android.content.ClipData;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageInfo;
import android.content.pm.PackageInstaller;
import android.net.Uri;
import android.os.Build;
import android.provider.Settings;
import cn.legadobox.companion.model.DeviceModels;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URI;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.Callable;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.zip.ZipFile;
import org.json.JSONArray;
import org.json.JSONObject;

public final class AppSelfUpdateManager {
    private static final String REPO = "legadobox/releases";
    private static final String CNB_REPO = "legadobox-jun3chou/legadobox-releases";
    private static final String CNB_BASE = "https://cnb.cool";
    private static final String CNB_MANIFEST_RAW_URL = CNB_BASE + "/" + CNB_REPO + "/-/git/raw/main/android-latest.json";
    private static final String CNB_RELEASES_JSON_URL = CNB_BASE + "/" + CNB_REPO + "/-/releases?page=1&page_size=20";
    private static final String MANIFEST_RAW_URL = "https://raw.githubusercontent.com/" + REPO + "/main/android-latest.json";
    private static final String PREF_NAME = "legadobox_companion";
    private static final String KEY_CACHE = "app_self_update_cache_v1";
    private static final String KEY_HISTORY = "app_release_history_v1";
    private static final String KEY_LAST_OK_MS = "app_self_update_last_ok_ms";
    private static final String KEY_LAST_ATTEMPT_MS = "app_self_update_last_attempt_ms";
    private static final String KEY_PENDING_INSTALL_PATH = "app_pending_apk_path";
    private static final String KEY_PENDING_INSTALL_MS = "app_pending_apk_ms";

    public static final long AUTO_CHECK_INTERVAL_MS = 24L * 60L * 60L * 1000L;
    public static final long AUTO_RETRY_COOLDOWN_MS = 60L * 60L * 1000L;
    private static final int MAX_APK_BYTES = 64 * 1024 * 1024;
    private static final String APK_CACHE_NAME = "legado-box-android-update.apk";
    private static final String APK_META_NAME = "android-update-meta.json";

    private static final String[] PROXY_PREFIXES = new String[]{
            "https://edgeone.gh-proxy.org/",
            "https://cdn.gh-proxy.org/",
            "https://hk.gh-proxy.org/",
            "https://gh-proxy.com/",
            "https://gh-proxy.org/",
            "https://gh.ddlc.top/"
    };

    private static final Pattern ASSET_VER_PATTERN = Pattern.compile(
            "(?i)^legado-box-android-v(\\d+(?:\\.\\d+){1,3}(?:[-+][A-Za-z0-9._-]+)?)\\.apk$");
    private static final Pattern TAG_VER_PATTERN = Pattern.compile(
            "(?i)^android-v(\\d+(?:\\.\\d+){1,3}(?:[-+][A-Za-z0-9._-]+)?)$");
    private static final Pattern ATOM_ENTRY_PATTERN = Pattern.compile(
            "(?is)<entry>(.*?)</entry>");
    private static final Pattern ATOM_TAG_LINK_PATTERN = Pattern.compile(
            "(?i)/releases/tag/(android-v\\d+(?:\\.\\d+){1,3}(?:[-+][A-Za-z0-9._-]+)?)\"");
    private static final Pattern ATOM_UPDATED_PATTERN = Pattern.compile(
            "(?is)<updated>(.*?)</updated>");
    private static final Pattern ATOM_CONTENT_PATTERN = Pattern.compile(
            "(?is)<content[^>]*>(.*?)</content>");
    private static final Pattern SHA256_HEX_PATTERN = Pattern.compile(
            "(?i)\\b([0-9a-f]{64})\\b");

    private AppSelfUpdateManager() {}

    public interface DownloadCallback {
        void onProgress(int percent, long downloadedBytes, long totalBytes, String viaMirror);
    }

    public static final class AppUpdateCheckResult {
        public final boolean ok;
        public final String currentVersion;
        public final String latestVersion;
        public final boolean hasUpdate;
        public final String releaseNotes;
        public final String publishedAt;
        public final String assetName;
        public final long assetSize;
        public final String expectedSha256;
        public final String downloadUrl;
        public final String releasePageUrl;
        public final String message;
        final String sha256Url;

        public AppUpdateCheckResult(
                boolean ok,
                String currentVersion,
                String latestVersion,
                boolean hasUpdate,
                String releaseNotes,
                String publishedAt,
                String assetName,
                long assetSize,
                String expectedSha256,
                String downloadUrl,
                String releasePageUrl,
                String message
        ) {
            this(ok, currentVersion, latestVersion, hasUpdate, releaseNotes, publishedAt,
                    assetName, assetSize, expectedSha256, downloadUrl, releasePageUrl, message, "");
        }

        AppUpdateCheckResult(
                boolean ok,
                String currentVersion,
                String latestVersion,
                boolean hasUpdate,
                String releaseNotes,
                String publishedAt,
                String assetName,
                long assetSize,
                String expectedSha256,
                String downloadUrl,
                String releasePageUrl,
                String message,
                String sha256Url
        ) {
            this.ok = ok;
            this.currentVersion = currentVersion != null ? currentVersion : "";
            this.latestVersion = latestVersion != null ? latestVersion : "";
            this.hasUpdate = hasUpdate;
            this.releaseNotes = releaseNotes != null ? releaseNotes : "";
            this.publishedAt = publishedAt != null ? publishedAt : "";
            this.assetName = assetName != null ? assetName : "";
            this.assetSize = Math.max(0L, assetSize);
            this.expectedSha256 = expectedSha256 != null ? expectedSha256 : "";
            this.downloadUrl = downloadUrl != null ? downloadUrl : "";
            this.releasePageUrl = releasePageUrl != null ? releasePageUrl : "";
            this.message = message != null ? message : "";
            this.sha256Url = sha256Url != null ? sha256Url : "";
        }

        AppUpdateCheckResult withSha256(String sha) {
            return new AppUpdateCheckResult(
                    ok, currentVersion, latestVersion, hasUpdate, releaseNotes, publishedAt,
                    assetName, assetSize, sha, downloadUrl, releasePageUrl, message, sha256Url);
        }

        public JSONObject toJson() {
            JSONObject obj = new JSONObject();
            try {
                obj.put("ok", ok);
                obj.put("currentVersion", currentVersion);
                obj.put("latestVersion", latestVersion);
                obj.put("hasUpdate", hasUpdate);
                obj.put("releaseNotes", releaseNotes);
                obj.put("publishedAt", publishedAt);
                obj.put("assetName", assetName);
                obj.put("assetSize", assetSize);
                obj.put("expectedSha256", expectedSha256);
                obj.put("downloadUrl", downloadUrl);
                obj.put("releasePageUrl", releasePageUrl);
                obj.put("message", message);
            } catch (Exception ignored) {
            }
            return obj;
        }

        public static AppUpdateCheckResult fromJson(JSONObject obj) {
            if (obj == null) return null;
            return new AppUpdateCheckResult(
                    obj.optBoolean("ok", false),
                    obj.optString("currentVersion", ""),
                    obj.optString("latestVersion", ""),
                    obj.optBoolean("hasUpdate", false),
                    obj.optString("releaseNotes", ""),
                    obj.optString("publishedAt", ""),
                    obj.optString("assetName", ""),
                    obj.optLong("assetSize", 0L),
                    obj.optString("expectedSha256", ""),
                    obj.optString("downloadUrl", ""),
                    obj.optString("releasePageUrl", ""),
                    obj.optString("message", "")
            );
        }
    }

    public static final class AtomReleaseCandidate {
        public final String tag;
        public final String version;
        public final String updated;
        public final String releaseNotes;

        public AtomReleaseCandidate(String tag, String version, String updated, String releaseNotes) {
            this.tag = tag;
            this.version = version;
            this.updated = updated;
            this.releaseNotes = releaseNotes;
        }
    }

    public static String getInstalledVersionName(Context ctx) {
        if (ctx == null) return "";
        try {
            PackageInfo pi = ctx.getPackageManager().getPackageInfo(ctx.getPackageName(), 0);
            return pi != null && pi.versionName != null ? pi.versionName.trim() : "";
        } catch (Exception ignored) {
            return "";
        }
    }

    public static boolean shouldAutoCheck(
            long nowMs,
            long lastOkMs,
            long lastAttemptMs,
            String cachedCurrentVer,
            String installedVer
    ) {
        String inst = installedVer != null ? installedVer.trim() : "";
        String cached = cachedCurrentVer != null ? cachedCurrentVer.trim() : "";
        if (!inst.isEmpty() && !cached.isEmpty() && !inst.equals(cached)) {
            return true;
        }
        if (lastOkMs > 0L && nowMs >= lastOkMs && (nowMs - lastOkMs) < AUTO_CHECK_INTERVAL_MS) {
            return false;
        }
        if (lastAttemptMs > 0L && nowMs >= lastAttemptMs && (nowMs - lastAttemptMs) < AUTO_RETRY_COOLDOWN_MS) {
            return false;
        }
        return true;
    }

    public static boolean shouldAutoCheckNow(Context ctx) {
        if (ctx == null) return false;
        SharedPreferences prefs = ctx.getApplicationContext().getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE);
        long now = System.currentTimeMillis();
        long lastOk = prefs.getLong(KEY_LAST_OK_MS, 0L);
        long lastAttempt = prefs.getLong(KEY_LAST_ATTEMPT_MS, 0L);
        String cachedVer = "";
        AppUpdateCheckResult cached = loadCachedResult(ctx);
        if (cached != null) {
            cachedVer = cached.currentVersion;
        }
        return shouldAutoCheck(now, lastOk, lastAttempt, cachedVer, getInstalledVersionName(ctx));
    }

    public static AppUpdateCheckResult loadCachedResult(Context ctx) {
        if (ctx == null) return null;
        SharedPreferences prefs = ctx.getApplicationContext().getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE);
        String raw = prefs.getString(KEY_CACHE, "");
        if (raw == null || raw.trim().isEmpty()) return null;
        try {
            AppUpdateCheckResult res = AppUpdateCheckResult.fromJson(new JSONObject(raw));
            if (res == null || !res.ok) return null;
            String installed = getInstalledVersionName(ctx);
            if (!installed.isEmpty() && !res.currentVersion.isEmpty() && !installed.equals(res.currentVersion)) {
                // Carry forward notes from versions that only stored the last check.
                prefs.edit().putString(KEY_HISTORY, AppReleaseHistory.remember(prefs.getString(KEY_HISTORY, "[]"), res))
                        .remove(KEY_CACHE).remove(KEY_LAST_OK_MS).apply();
                return null;
            }
            return res;
        } catch (Exception ignored) {
            return null;
        }
    }

    public static List<AppReleaseHistory.Entry> releaseHistory(Context ctx, String installed, AppUpdateCheckResult check) {
        SharedPreferences prefs = ctx.getApplicationContext().getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE);
        return AppReleaseHistory.load(ctx, prefs.getString(KEY_HISTORY, "[]"), installed, check);
    }

    private static void saveCacheResult(Context ctx, AppUpdateCheckResult res, long attemptMs) {
        if (ctx == null) return;
        SharedPreferences prefs = ctx.getApplicationContext().getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE);
        SharedPreferences.Editor ed = prefs.edit().putLong(KEY_LAST_ATTEMPT_MS, attemptMs);
        if (res != null && res.ok) {
            ed.putLong(KEY_LAST_OK_MS, attemptMs);
            ed.putString(KEY_CACHE, res.toJson().toString());
            ed.putString(KEY_HISTORY, AppReleaseHistory.remember(prefs.getString(KEY_HISTORY, "[]"), res));
        }
        ed.apply();
    }

    public static String extractAndroidVersionFromAssetName(String assetName) {
        if (assetName == null) return "";
        Matcher m = ASSET_VER_PATTERN.matcher(assetName.trim());
        return m.matches() ? m.group(1) : "";
    }

    public static String extractAndroidVersionFromTag(String tag) {
        if (tag == null) return "";
        Matcher m = TAG_VER_PATTERN.matcher(tag.trim());
        return m.matches() ? m.group(1) : "";
    }

    private static boolean hasPrereleaseSuffix(String raw) {
        if (raw == null) return false;
        String s = raw.trim();
        if (s.startsWith("v") || s.startsWith("V")) {
            s = s.substring(1).trim();
        }
        int plus = s.indexOf('+');
        if (plus >= 0) s = s.substring(0, plus);
        return s.indexOf('-') >= 0;
    }

    public static boolean isNewerVersion(String currentVersion, String latestVersion) {
        String cur = currentVersion != null ? currentVersion.trim() : "";
        String lat = latestVersion != null ? latestVersion.trim() : "";
        if (cur.isEmpty() || lat.isEmpty()) return false;
        int cmp = DeviceModels.compareSemver(cur, lat);
        if (cmp != 0) {
            return cmp < 0;
        }
        return hasPrereleaseSuffix(cur) && !hasPrereleaseSuffix(lat);
    }

    public static AppUpdateCheckResult parseManifestJson(String json, String currentVersion) {
        String curVer = currentVersion != null ? currentVersion.trim() : "";
        if (json == null || json.trim().isEmpty()) {
            return failResult(curVer, "清单内容为空");
        }
        try {
            JSONObject obj = new JSONObject(json);
            String ver = obj.optString("version", "").trim();
            if (ver.startsWith("v") || ver.startsWith("V")) {
                ver = ver.substring(1).trim();
            }
            String dlUrl = obj.optString("downloadUrl", "").trim();
            if (ver.isEmpty() || dlUrl.isEmpty() || !isAllowedUpdateUrl(dlUrl)) {
                return failResult(curVer, "清单版本或下载地址无效");
            }
            String assetName = obj.optString("assetName", "").trim();
            if (assetName.isEmpty()) {
                assetName = "legado-box-android-v" + ver + ".apk";
            }
            long assetSize = Math.max(0L, obj.optLong("assetSize", 0L));
            String sha = obj.optString("sha256", "").trim().toLowerCase(Locale.ROOT);
            String releasePageUrl = obj.optString("releasePageUrl", "").trim();
            if (releasePageUrl.isEmpty()) {
                releasePageUrl = "https://github.com/" + REPO + "/releases/tag/android-v" + ver;
            }
            boolean hasUpdate = isNewerVersion(curVer, ver);
            String msg = hasUpdate ? ("发现新版本 v" + ver) : "当前已是最新版本";
            return new AppUpdateCheckResult(
                    true,
                    curVer,
                    ver,
                    hasUpdate,
                    obj.optString("releaseNotes", "").trim(),
                    obj.optString("publishedAt", "").trim(),
                    assetName,
                    assetSize,
                    sha,
                    dlUrl,
                    releasePageUrl,
                    msg
            );
        } catch (Exception e) {
            return failResult(curVer, "解析更新清单失败：" + e.getMessage());
        }
    }

    public static boolean isAllowedUpdateUrl(String rawUrl) {
        if (rawUrl == null || rawUrl.trim().isEmpty()) return false;
        try {
            URI uri = URI.create(rawUrl.trim());
            String scheme = uri.getScheme() != null ? uri.getScheme().toLowerCase(Locale.ROOT) : "";
            String host = uri.getHost() != null ? uri.getHost().toLowerCase(Locale.ROOT) : "";
            if (host.isEmpty()) return false;
            if ("http".equals(scheme)) {
                return "127.0.0.1".equals(host) || "localhost".equals(host);
            }
            if (!"https".equals(scheme)) return false;
            if ("github.com".equals(host)
                    || "api.github.com".equals(host)
                    || "objects.githubusercontent.com".equals(host)
                    || "release-assets.githubusercontent.com".equals(host)
                    || "cnb.cool".equals(host)
                    || "asset.cnb.cool".equals(host)
                    || "gh-proxy.com".equals(host)
                    || "gh-proxy.org".equals(host)
                    || "edgeone.gh-proxy.org".equals(host)
                    || "cdn.gh-proxy.org".equals(host)
                    || "hk.gh-proxy.org".equals(host)
                    || "gh.ddlc.top".equals(host)
                    || "gh.dpik.top".equals(host)) {
                return true;
            }
            return host.endsWith(".githubusercontent.com")
                    || host.endsWith(".cnb.cool")
                    || host.endsWith(".gh-proxy.org")
                    || host.endsWith(".gh-proxy.com");
        } catch (Exception ignored) {
            return false;
        }
    }

    public static AppUpdateCheckResult parseReleasesApiJson(String json, String currentVersion) {
        String curVer = currentVersion != null ? currentVersion.trim() : "";
        if (json == null || json.trim().isEmpty()) {
            return new AppUpdateCheckResult(false, curVer, "", false, "", "", "", 0L, "", "", "", "检查更新返回为空");
        }
        try {
            JSONArray releases = new JSONArray(json);
            AppUpdateCheckResult best = null;
            for (int i = 0; i < releases.length(); i++) {
                JSONObject rel = releases.optJSONObject(i);
                if (rel == null || rel.optBoolean("draft", false)) continue;
                String tag = rel.optString("tag_name", "").trim();
                String tagVer = extractAndroidVersionFromTag(tag);
                JSONArray assets = rel.optJSONArray("assets");
                if (assets == null || assets.length() == 0) continue;

                String assetName = "";
                String dlUrl = "";
                long assetSize = 0L;
                String expectedSha = "";
                String assetVer = "";
                for (int j = 0; j < assets.length(); j++) {
                    JSONObject a = assets.optJSONObject(j);
                    if (a == null) continue;
                    String name = a.optString("name", "").trim();
                    String low = name.toLowerCase(Locale.ROOT);
                    if (!low.endsWith(".apk")) continue;
                    String parsedVer = extractAndroidVersionFromAssetName(name);
                    if (parsedVer.isEmpty() && tagVer.isEmpty()) continue;
                    assetName = name;
                    assetVer = !parsedVer.isEmpty() ? parsedVer : tagVer;
                    dlUrl = a.optString("browser_download_url", "").trim();
                    assetSize = a.optLong("size", 0L);
                    String digest = a.optString("digest", "").trim();
                    if (digest.toLowerCase(Locale.ROOT).startsWith("sha256:")) {
                        expectedSha = digest.substring("sha256:".length()).trim().toLowerCase(Locale.ROOT);
                    }
                    if (expectedSha.isEmpty() && "sha256".equalsIgnoreCase(a.optString("hash_algo", "").trim())) {
                        String hv = a.optString("hash_value", "").trim().toLowerCase(Locale.ROOT);
                        if (SHA256_HEX_PATTERN.matcher(hv).matches()) {
                            expectedSha = hv;
                        }
                    }
                    if (!parsedVer.isEmpty()) break;
                }
                if (dlUrl.isEmpty() || assetVer.isEmpty()) continue;

                String shaUrl = "";
                if (expectedSha.isEmpty()) {
                    String expectedShaFile = (assetName + ".sha256").toLowerCase(Locale.ROOT);
                    for (int j = 0; j < assets.length(); j++) {
                        JSONObject a = assets.optJSONObject(j);
                        if (a == null) continue;
                        if (expectedShaFile.equals(a.optString("name", "").trim().toLowerCase(Locale.ROOT))) {
                            shaUrl = a.optString("browser_download_url", "").trim();
                            break;
                        }
                    }
                }

                String pageUrl = rel.optString("html_url", "").trim();
                if (pageUrl.isEmpty() && !tag.isEmpty()) {
                    pageUrl = dlUrl.startsWith(CNB_BASE + "/")
                            ? (CNB_BASE + "/" + CNB_REPO + "/-/releases/tag/" + tag)
                            : ("https://github.com/" + REPO + "/releases/tag/" + tag);
                }

                if (best == null || isNewerVersion(best.latestVersion, assetVer)) {
                    boolean hasUpdate = isNewerVersion(curVer, assetVer);
                    String msg = hasUpdate ? ("发现新版本 v" + assetVer) : "当前已是最新版本";
                    best = new AppUpdateCheckResult(
                            true,
                            curVer,
                            assetVer,
                            hasUpdate,
                            rel.optString("body", "").trim(),
                            rel.optString("published_at", "").trim(),
                            assetName,
                            assetSize,
                            expectedSha,
                            dlUrl,
                            pageUrl,
                            msg,
                            shaUrl
                    );
                }
            }
            if (best != null) {
                return best;
            }
            return new AppUpdateCheckResult(
                    true,
                    curVer,
                    curVer,
                    false,
                    "",
                    "",
                    "",
                    0L,
                    "",
                    "",
                    "https://github.com/" + REPO + "/releases",
                    "当前已是最新版本"
            );
        } catch (Exception e) {
            return new AppUpdateCheckResult(false, curVer, "", false, "", "", "", 0L, "", "", "", "解析更新信息失败：" + e.getMessage());
        }
    }

    public static List<AtomReleaseCandidate> parseAtomCandidates(String atomXml) {
        List<AtomReleaseCandidate> out = new ArrayList<>();
        if (atomXml == null || atomXml.isEmpty()) return out;
        Matcher entryMatcher = ATOM_ENTRY_PATTERN.matcher(atomXml);
        while (entryMatcher.find()) {
            String entry = entryMatcher.group(1);
            Matcher tagMatcher = ATOM_TAG_LINK_PATTERN.matcher(entry);
            if (!tagMatcher.find()) continue;
            String tag = tagMatcher.group(1);
            String ver = extractAndroidVersionFromTag(tag);
            if (ver.isEmpty()) continue;
            String updated = "";
            Matcher updMatcher = ATOM_UPDATED_PATTERN.matcher(entry);
            if (updMatcher.find()) {
                updated = updMatcher.group(1).trim();
            }
            String contentHtml = "";
            Matcher cntMatcher = ATOM_CONTENT_PATTERN.matcher(entry);
            if (cntMatcher.find()) {
                contentHtml = unescapeXmlEntities(cntMatcher.group(1));
            }
            out.add(new AtomReleaseCandidate(tag, ver, updated, atomHtmlToReleaseNotes(contentHtml)));
        }
        Collections.sort(out, new Comparator<AtomReleaseCandidate>() {
            @Override
            public int compare(AtomReleaseCandidate a, AtomReleaseCandidate b) {
                int verCmp = DeviceModels.compareSemver(b.version, a.version);
                if (verCmp != 0) return verCmp;
                return b.updated.compareTo(a.updated);
            }
        });
        return out;
    }

    public static String atomHtmlToReleaseNotes(String rawHtml) {
        if (rawHtml == null) return "";
        String s = rawHtml.trim();
        if (s.isEmpty()) return "";
        s = s.replace("\r\n", "\n");
        s = s.replaceAll("(?is)<li[^>]*>", "- ");
        s = s.replaceAll("(?is)<h[1-6][^>]*>", "### ");
        s = s.replaceAll("(?is)<br\\s*/?>|</(?:p|div|li|h[1-6]|ul|ol|blockquote)>", "\n");
        s = s.replaceAll("(?is)</?code[^>]*>", "`");
        s = s.replaceAll("(?is)</?(?:strong|b)[^>]*>", "**");
        s = s.replaceAll("(?s)<[^>]+>", "");
        s = unescapeHtmlEntities(s);
        StringBuilder sb = new StringBuilder();
        for (String line : s.split("\n")) {
            String trimmed = line.trim();
            if (trimmed.isEmpty()) continue;
            if (sb.length() > 0) sb.append('\n');
            sb.append(trimmed);
        }
        return sb.toString();
    }

    private static String unescapeXmlEntities(String s) {
        if (s == null || s.isEmpty()) return "";
        return s.replace("&lt;", "<")
                .replace("&gt;", ">")
                .replace("&quot;", "\"")
                .replace("&#39;", "'")
                .replace("&apos;", "'")
                .replace("&amp;", "&");
    }

    private static String unescapeHtmlEntities(String s) {
        return unescapeXmlEntities(s).replace("&nbsp;", " ");
    }

    public static AppUpdateCheckResult checkForUpdate(Context ctx, String currentVersion, boolean saveCache) {
        String curVer = (currentVersion != null && !currentVersion.trim().isEmpty())
                ? currentVersion.trim()
                : getInstalledVersionName(ctx);
        long attemptMs = System.currentTimeMillis();
        final AtomicBoolean cancelled = new AtomicBoolean(false);
        ExecutorService racePool = Executors.newFixedThreadPool(3);
        try {
            Future<AppUpdateCheckResult> cnbFuture = racePool.submit(new Callable<AppUpdateCheckResult>() {
                @Override
                public AppUpdateCheckResult call() {
                    return checkViaCnb(curVer, cancelled);
                }
            });
            Future<AppUpdateCheckResult> apiFuture = racePool.submit(new Callable<AppUpdateCheckResult>() {
                @Override
                public AppUpdateCheckResult call() {
                    return checkViaGitHubApi(curVer, cancelled);
                }
            });
            Future<AppUpdateCheckResult> proxyFuture = racePool.submit(new Callable<AppUpdateCheckResult>() {
                @Override
                public AppUpdateCheckResult call() {
                    return checkViaProxyManifestOrAtom(curVer, cancelled);
                }
            });

            AppUpdateCheckResult cnbRes = null;
            AppUpdateCheckResult apiRes = null;
            AppUpdateCheckResult proxyRes = null;
            long deadline = System.currentTimeMillis() + 18000L;
            while ((cnbRes == null || apiRes == null || proxyRes == null) && System.currentTimeMillis() < deadline) {
                if (cnbRes == null && cnbFuture.isDone()) {
                    try { cnbRes = cnbFuture.get(); } catch (Exception e) { cnbRes = failResult(curVer, e.getMessage()); }
                    if (cnbRes != null && cnbRes.ok && cnbRes.hasUpdate) {
                        cancelled.set(true);
                        apiFuture.cancel(true);
                        proxyFuture.cancel(true);
                        if (saveCache) saveCacheResult(ctx, cnbRes, attemptMs);
                        return cnbRes;
                    }
                }
                if (apiRes == null && apiFuture.isDone()) {
                    try { apiRes = apiFuture.get(); } catch (Exception e) { apiRes = failResult(curVer, e.getMessage()); }
                    if (apiRes != null && apiRes.ok && apiRes.hasUpdate) {
                        cancelled.set(true);
                        cnbFuture.cancel(true);
                        proxyFuture.cancel(true);
                        if (saveCache) saveCacheResult(ctx, apiRes, attemptMs);
                        return apiRes;
                    }
                }
                if (proxyRes == null && proxyFuture.isDone()) {
                    try { proxyRes = proxyFuture.get(); } catch (Exception e) { proxyRes = failResult(curVer, e.getMessage()); }
                    if (proxyRes != null && proxyRes.ok && proxyRes.hasUpdate) {
                        cancelled.set(true);
                        cnbFuture.cancel(true);
                        apiFuture.cancel(true);
                        if (saveCache) saveCacheResult(ctx, proxyRes, attemptMs);
                        return proxyRes;
                    }
                }
                if (cnbRes != null && apiRes != null && proxyRes != null) break;
                try {
                    Thread.sleep(60L);
                } catch (InterruptedException ie) {
                    Thread.currentThread().interrupt();
                    break;
                }
            }

            cancelled.set(true);
            if (cnbRes == null && cnbFuture.isDone()) {
                try { cnbRes = cnbFuture.get(100L, TimeUnit.MILLISECONDS); } catch (Exception ignored) {}
            }
            if (apiRes == null && apiFuture.isDone()) {
                try { apiRes = apiFuture.get(100L, TimeUnit.MILLISECONDS); } catch (Exception ignored) {}
            }
            if (proxyRes == null && proxyFuture.isDone()) {
                try { proxyRes = proxyFuture.get(100L, TimeUnit.MILLISECONDS); } catch (Exception ignored) {}
            }

            AppUpdateCheckResult chosen = null;
            AppUpdateCheckResult[] order = new AppUpdateCheckResult[]{cnbRes, apiRes, proxyRes};
            for (AppUpdateCheckResult r : order) {
                if (r != null && r.ok) {
                    if (chosen == null || isNewerVersion(chosen.latestVersion, r.latestVersion)) {
                        chosen = r;
                    }
                }
            }
            if (chosen == null) {
                for (AppUpdateCheckResult r : order) {
                    if (r != null) { chosen = r; break; }
                }
            }
            if (chosen == null) {
                chosen = failResult(curVer, "检查更新超时，请稍后重试");
            }

            if (saveCache) saveCacheResult(ctx, chosen, attemptMs);
            return chosen;
        } finally {
            cancelled.set(true);
            racePool.shutdownNow();
        }
    }

    private static AppUpdateCheckResult checkViaCnb(String curVer, AtomicBoolean cancelled) {
        if (cancelled.get()) return failResult(curVer, "已取消");
        try {
            String json = httpGetText(CNB_MANIFEST_RAW_URL, 5000, null);
            AppUpdateCheckResult res = parseManifestJson(json, curVer);
            if (res.ok) {
                return res;
            }
        } catch (Exception ignored) {
        }
        if (cancelled.get()) return failResult(curVer, "已取消");
        try {
            String json = httpGetText(CNB_RELEASES_JSON_URL, 6000, "application/json");
            AppUpdateCheckResult res = parseReleasesApiJson(json, curVer);
            if (res.ok && res.hasUpdate && res.expectedSha256.isEmpty() && !res.sha256Url.isEmpty() && !cancelled.get()) {
                String sha = fetchSha256Text(res.sha256Url);
                if (!sha.isEmpty()) {
                    res = res.withSha256(sha);
                }
            }
            return res;
        } catch (Exception e) {
            return failResult(curVer, "CNB: " + e.getMessage());
        }
    }

    private static AppUpdateCheckResult failResult(String curVer, String err) {
        String msg = (err != null && !err.trim().isEmpty()) ? err.trim() : "无法连接更新源";
        return new AppUpdateCheckResult(false, curVer, "", false, "", "", "", 0L, "", "", "", msg);
    }

    private static AppUpdateCheckResult checkViaGitHubApi(String curVer, AtomicBoolean cancelled) {
        if (cancelled.get()) return failResult(curVer, "已取消");
        try {
            String apiUrl = "https://api.github.com/repos/" + REPO + "/releases?per_page=50";
            String json = httpGetText(apiUrl, 6000, "application/vnd.github+json");
            AppUpdateCheckResult res = parseReleasesApiJson(json, curVer);
            if (res.ok && res.hasUpdate && res.expectedSha256.isEmpty() && !res.sha256Url.isEmpty() && !cancelled.get()) {
                String sha = fetchSha256Text(res.sha256Url);
                if (!sha.isEmpty()) {
                    res = res.withSha256(sha);
                }
            }
            return res;
        } catch (Exception e) {
            return failResult(curVer, "GitHub API: " + e.getMessage());
        }
    }

    private static AppUpdateCheckResult checkViaProxyManifestOrAtom(String curVer, AtomicBoolean cancelled) {
        for (String prefix : PROXY_PREFIXES) {
            if (cancelled.get()) return failResult(curVer, "已取消");
            try {
                String json = httpGetText(prefix + MANIFEST_RAW_URL, 5000, null);
                AppUpdateCheckResult res = parseManifestJson(json, curVer);
                if (res.ok) {
                    return res;
                }
            } catch (Exception ignored) {
            }
        }
        if (!cancelled.get()) {
            try {
                String json = httpGetText(MANIFEST_RAW_URL, 5000, null);
                AppUpdateCheckResult res = parseManifestJson(json, curVer);
                if (res.ok) {
                    return res;
                }
            } catch (Exception ignored) {
            }
        }
        return checkViaProxyAtom(curVer, cancelled);
    }

    private static AppUpdateCheckResult checkViaProxyAtom(String curVer, AtomicBoolean cancelled) {
        String atomUrl = "https://github.com/" + REPO + "/releases.atom";
        String lastErr = "所有公共加速源均不可达";
        for (String prefix : PROXY_PREFIXES) {
            if (cancelled.get()) return failResult(curVer, "已取消");
            try {
                String xml = httpGetText(prefix + atomUrl, 6000, null);
                if (!xml.contains("<feed") && !xml.contains("<entry")) {
                    continue;
                }
                List<AtomReleaseCandidate> candidates = parseAtomCandidates(xml);
                if (candidates.isEmpty()) {
                    return new AppUpdateCheckResult(
                            true, curVer, curVer, false, "", "", "", 0L, "", "",
                            "https://github.com/" + REPO + "/releases", "当前已是最新版本");
                }
                int limit = Math.min(6, candidates.size());
                for (int i = 0; i < limit; i++) {
                    if (cancelled.get()) return failResult(curVer, "已取消");
                    AtomReleaseCandidate cand = candidates.get(i);
                    String assetName = "legado-box-android-v" + cand.version + ".apk";
                    String dlUrl = "https://github.com/" + REPO + "/releases/download/" + cand.tag + "/" + assetName;
                    long assetSize = probeApkAsset(prefix + dlUrl);
                    if (assetSize < 0L) continue;
                    String sha = fetchSha256Text(prefix + dlUrl + ".sha256");
                    boolean hasUpdate = isNewerVersion(curVer, cand.version);
                    String msg = hasUpdate ? ("发现新版本 v" + cand.version) : "当前已是最新版本";
                    return new AppUpdateCheckResult(
                            true,
                            curVer,
                            cand.version,
                            hasUpdate,
                            cand.releaseNotes,
                            cand.updated,
                            assetName,
                            assetSize,
                            sha,
                            dlUrl,
                            "https://github.com/" + REPO + "/releases/tag/" + cand.tag,
                            msg
                    );
                }
            } catch (Exception e) {
                lastErr = e.getMessage();
            }
        }
        return failResult(curVer, lastErr);
    }

    private static long probeApkAsset(String assetUrl) {
        if (!isAllowedUpdateUrl(assetUrl)) return -1L;
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(assetUrl).openConnection();
            conn.setRequestMethod("HEAD");
            conn.setConnectTimeout(5000);
            conn.setReadTimeout(5000);
            conn.setInstanceFollowRedirects(true);
            conn.setRequestProperty("User-Agent", "LegadoBoxCompanion/1.0");
            int code = conn.getResponseCode();
            String ct = conn.getContentType() != null ? conn.getContentType().toLowerCase(Locale.ROOT) : "";
            if (code == HttpURLConnection.HTTP_OK && !ct.startsWith("text/html")) {
                long len = conn.getContentLengthLong();
                if (len > 0L && len < 1024L) return -1L;
                return Math.max(0L, len);
            }
            if (code != 405 && code != 501) {
                return -1L;
            }
        } catch (Exception ignored) {
            return -1L;
        } finally {
            if (conn != null) conn.disconnect();
        }

        HttpURLConnection getConn = null;
        try {
            getConn = (HttpURLConnection) new URL(assetUrl).openConnection();
            getConn.setRequestMethod("GET");
            getConn.setConnectTimeout(5000);
            getConn.setReadTimeout(5000);
            getConn.setInstanceFollowRedirects(true);
            getConn.setRequestProperty("User-Agent", "LegadoBoxCompanion/1.0");
            getConn.setRequestProperty("Range", "bytes=0-3");
            int code = getConn.getResponseCode();
            String ct = getConn.getContentType() != null ? getConn.getContentType().toLowerCase(Locale.ROOT) : "";
            if ((code != HttpURLConnection.HTTP_OK && code != HttpURLConnection.HTTP_PARTIAL) || ct.startsWith("text/html")) {
                return -1L;
            }
            try (InputStream is = getConn.getInputStream()) {
                byte[] magic = new byte[4];
                int read = 0;
                while (read < 4) {
                    int n = is.read(magic, read, 4 - read);
                    if (n == -1) break;
                    read += n;
                }
                if (read < 4 || magic[0] != 'P' || magic[1] != 'K' || magic[2] != 0x03 || magic[3] != 0x04) {
                    return -1L;
                }
                return Math.max(0L, getConn.getContentLengthLong());
            }
        } catch (Exception ignored) {
            return -1L;
        } finally {
            if (getConn != null) getConn.disconnect();
        }
    }

    private static String fetchSha256Text(String urlStr) {
        if (!isAllowedUpdateUrl(urlStr)) return "";
        try {
            String text = httpGetText(urlStr, 4500, null);
            Matcher m = SHA256_HEX_PATTERN.matcher(text);
            return m.find() ? m.group(1).toLowerCase(Locale.ROOT) : "";
        } catch (Exception ignored) {
            return "";
        }
    }

    private static String httpGetText(String urlStr, int timeoutMs, String acceptHeader) throws IOException {
        if (!isAllowedUpdateUrl(urlStr)) {
            throw new IOException("不支持的地址");
        }
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(urlStr).openConnection();
            conn.setRequestMethod("GET");
            conn.setConnectTimeout(timeoutMs);
            conn.setReadTimeout(timeoutMs);
            conn.setInstanceFollowRedirects(true);
            conn.setRequestProperty("User-Agent", "LegadoBoxCompanion/1.0");
            if (acceptHeader != null && !acceptHeader.isEmpty()) {
                conn.setRequestProperty("Accept", acceptHeader);
            }
            int code = conn.getResponseCode();
            if (code < 200 || code >= 300) {
                throw new IOException("HTTP " + code);
            }
            String ct = conn.getContentType() != null ? conn.getContentType().toLowerCase(Locale.ROOT) : "";
            if (acceptHeader == null && ct.startsWith("text/html")) {
                throw new IOException("加速源返回了网页");
            }
            try (InputStream is = conn.getInputStream()) {
                ByteArrayOutputStream bos = new ByteArrayOutputStream();
                byte[] buf = new byte[8192];
                int n;
                int total = 0;
                while ((n = is.read(buf)) != -1) {
                    if (total + n > 1024 * 1024) break;
                    bos.write(buf, 0, n);
                    total += n;
                }
                return new String(bos.toByteArray(), StandardCharsets.UTF_8);
            }
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    public static File findVerifiedCachedApk(Context ctx, AppUpdateCheckResult check) {
        if (ctx == null || check == null || check.latestVersion.isEmpty()) return null;
        File dir = InstallPackageManager.getCacheDir(ctx);
        File apk = new File(dir, APK_CACHE_NAME);
        File meta = new File(dir, APK_META_NAME);
        if (!apk.exists() || !apk.isFile() || !meta.exists() || apk.length() < 1024L) {
            return null;
        }
        try {
            byte[] metaBytes = readSmallFile(meta, 8192);
            JSONObject obj = new JSONObject(new String(metaBytes, StandardCharsets.UTF_8));
            String cachedVer = obj.optString("version", "").trim();
            if (!check.latestVersion.equals(cachedVer)) {
                return null;
            }
            if (check.assetSize > 0L && apk.length() != check.assetSize) {
                clearCachedApk(ctx);
                return null;
            }
            if (!isValidApkArchive(apk)) {
                clearCachedApk(ctx);
                return null;
            }
            String sha = sha256File(apk);
            if (!check.expectedSha256.isEmpty() && !check.expectedSha256.equalsIgnoreCase(sha)) {
                clearCachedApk(ctx);
                return null;
            }
            return apk;
        } catch (Exception ignored) {
            return null;
        }
    }

    public static File downloadApkWithMirrors(Context ctx, AppUpdateCheckResult check, DownloadCallback cb) throws IOException {
        if (ctx == null || check == null || check.downloadUrl.isEmpty()) {
            throw new IOException("缺少有效的安装包下载地址");
        }
        File cached = findVerifiedCachedApk(ctx, check);
        if (cached != null) {
            if (cb != null) cb.onProgress(100, cached.length(), cached.length(), "cache");
            return cached;
        }
        if (!isAllowedUpdateUrl(check.downloadUrl)) {
            throw new IOException("不支持的下载地址");
        }

        List<String[]> candidates = new ArrayList<>();
        String ghPrefix = "https://github.com/" + REPO + "/releases/download/";
        String cnbPrefix = CNB_BASE + "/" + CNB_REPO + "/-/releases/download/";
        String cnbUrl = null;
        String ghUrl = null;
        if (check.downloadUrl.startsWith(ghPrefix)) {
            String rest = check.downloadUrl.substring(ghPrefix.length());
            cnbUrl = cnbPrefix + rest;
            ghUrl = check.downloadUrl;
        } else if (check.downloadUrl.startsWith(cnbPrefix)) {
            String rest = check.downloadUrl.substring(cnbPrefix.length());
            cnbUrl = check.downloadUrl;
            ghUrl = ghPrefix + rest;
        }
        if (cnbUrl != null) {
            candidates.add(new String[]{cnbUrl, "cnb.cool"});
        }
        if (ghUrl != null) {
            for (String prefix : PROXY_PREFIXES) {
                String hostLabel = URI.create(prefix).getHost();
                candidates.add(new String[]{prefix + ghUrl, hostLabel != null ? hostLabel : "mirror"});
            }
            candidates.add(new String[]{ghUrl, "github.com"});
        } else {
            candidates.add(new String[]{check.downloadUrl, "direct"});
        }

        File dir = InstallPackageManager.getCacheDir(ctx);
        File dst = new File(dir, APK_CACHE_NAME);
        File tmp = new File(dir, APK_CACHE_NAME + ".tmp");
        IOException lastErr = null;
        for (String[] cand : candidates) {
            String url = cand[0];
            String label = cand[1];
            if (!isAllowedUpdateUrl(url)) continue;
            try {
                String gotSha = streamDownloadApk(url, tmp, check.assetSize, label, cb);
                if (!check.expectedSha256.isEmpty() && !check.expectedSha256.equalsIgnoreCase(gotSha)) {
                    throw new IOException("安装包 SHA-256 校验失败");
                }
                if (dst.exists()) {
                    //noinspection ResultOfMethodCallIgnored
                    dst.delete();
                }
                if (!tmp.renameTo(dst)) {
                    throw new IOException("写入缓存文件失败");
                }
                saveApkMeta(dir, check.latestVersion, gotSha, dst.length());
                return dst;
            } catch (IOException e) {
                lastErr = e;
                if (tmp.exists()) {
                    //noinspection ResultOfMethodCallIgnored
                    tmp.delete();
                }
            }
        }
        throw lastErr != null ? lastErr : new IOException("下载安装包失败");
    }

    private static String streamDownloadApk(
            String urlStr,
            File tmpFile,
            long hintTotalBytes,
            String mirrorLabel,
            DownloadCallback cb
    ) throws IOException {
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(urlStr).openConnection();
            conn.setRequestMethod("GET");
            conn.setConnectTimeout(15000);
            conn.setReadTimeout(60000);
            conn.setInstanceFollowRedirects(true);
            conn.setRequestProperty("User-Agent", "LegadoBoxCompanion/1.0");
            int code = conn.getResponseCode();
            if (code < 200 || code >= 300) {
                throw new IOException("HTTP " + code);
            }
            String ct = conn.getContentType() != null ? conn.getContentType().toLowerCase(Locale.ROOT) : "";
            if (ct.startsWith("text/html")) {
                throw new IOException("下载源返回了网页");
            }
            long contentLength = conn.getContentLengthLong();
            long totalBytes = contentLength > 0L ? contentLength : hintTotalBytes;
            if (totalBytes > MAX_APK_BYTES) {
                throw new IOException("安装包体积超出限制");
            }

            MessageDigest md = MessageDigest.getInstance("SHA-256");
            try (InputStream is = conn.getInputStream();
                 FileOutputStream fos = new FileOutputStream(tmpFile)) {
                byte[] buf = new byte[16384];
                long downloaded = 0L;
                int lastPct = -1;
                boolean checkedMagic = false;
                byte[] head = new byte[4];
                int headLen = 0;

                int n;
                while ((n = is.read(buf)) != -1) {
                    if (downloaded + n > MAX_APK_BYTES) {
                        throw new IOException("安装包体积超出限制");
                    }
                    if (!checkedMagic) {
                        int copy = Math.min(4 - headLen, n);
                        System.arraycopy(buf, 0, head, headLen, copy);
                        headLen += copy;
                        if (headLen == 4) {
                            if (head[0] != 'P' || head[1] != 'K' || head[2] != 0x03 || head[3] != 0x04) {
                                throw new IOException("下载内容不是有效的 APK 安装包");
                            }
                            checkedMagic = true;
                        }
                    }
                    fos.write(buf, 0, n);
                    md.update(buf, 0, n);
                    downloaded += n;
                    if (cb != null) {
                        int pct = totalBytes > 0L
                                ? (int) Math.min(99L, (downloaded * 100L) / totalBytes)
                                : 50;
                        if (pct != lastPct) {
                            lastPct = pct;
                            cb.onProgress(pct, downloaded, totalBytes, mirrorLabel);
                        }
                    }
                }
                if (!checkedMagic || downloaded < 1024L) {
                    throw new IOException("安装包不完整");
                }
                if (contentLength > 0L && downloaded != contentLength) {
                    throw new IOException("安装包下载不完整（" + downloaded + "/" + contentLength + " 字节）");
                }
                if (contentLength <= 0L && hintTotalBytes > 0L && downloaded != hintTotalBytes) {
                    throw new IOException("安装包体积与清单不符（" + downloaded + "/" + hintTotalBytes + " 字节）");
                }
                fos.getFD().sync();
            }
            if (!isValidApkArchive(tmpFile)) {
                throw new IOException("下载的安装包结构不完整，请重试");
            }
            if (cb != null) {
                cb.onProgress(100, tmpFile.length(), Math.max(totalBytes, tmpFile.length()), mirrorLabel);
            }
            byte[] digest = md.digest();
            StringBuilder hex = new StringBuilder(digest.length * 2);
            for (byte b : digest) {
                hex.append(String.format(Locale.ROOT, "%02x", b));
            }
            return hex.toString();
        } catch (IOException e) {
            throw e;
        } catch (Exception e) {
            throw new IOException(e.getMessage(), e);
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    private static void saveApkMeta(File cacheDir, String version, String sha256, long size) {
        try {
            JSONObject obj = new JSONObject();
            obj.put("version", version);
            obj.put("sha256", sha256);
            obj.put("size", size);
            obj.put("savedUnix", System.currentTimeMillis() / 1000L);
            File meta = new File(cacheDir, APK_META_NAME);
            try (FileOutputStream fos = new FileOutputStream(meta)) {
                fos.write(obj.toString().getBytes(StandardCharsets.UTF_8));
                fos.getFD().sync();
            }
        } catch (Exception ignored) {
        }
    }

    private static boolean isValidZipMagic(File f) {
        try (FileInputStream fis = new FileInputStream(f)) {
            byte[] magic = new byte[4];
            int n = fis.read(magic);
            return n == 4 && magic[0] == 'P' && magic[1] == 'K' && magic[2] == 0x03 && magic[3] == 0x04;
        } catch (Exception ignored) {
            return false;
        }
    }

    private static String sha256File(File f) throws Exception {
        MessageDigest md = MessageDigest.getInstance("SHA-256");
        try (FileInputStream fis = new FileInputStream(f)) {
            byte[] buf = new byte[16384];
            int n;
            while ((n = fis.read(buf)) != -1) {
                md.update(buf, 0, n);
            }
        }
        byte[] digest = md.digest();
        StringBuilder hex = new StringBuilder(digest.length * 2);
        for (byte b : digest) {
            hex.append(String.format(Locale.ROOT, "%02x", b));
        }
        return hex.toString();
    }

    private static byte[] readSmallFile(File f, int maxBytes) throws IOException {
        try (FileInputStream fis = new FileInputStream(f)) {
            ByteArrayOutputStream bos = new ByteArrayOutputStream();
            byte[] buf = new byte[2048];
            int n;
            int total = 0;
            while ((n = fis.read(buf)) != -1) {
                if (total + n > maxBytes) break;
                bos.write(buf, 0, n);
                total += n;
            }
            return bos.toByteArray();
        }
    }

    public static boolean isValidApkArchive(File f) {
        if (f == null || !f.exists() || !f.isFile() || f.length() < 1024L || !isValidZipMagic(f)) {
            return false;
        }
        try (ZipFile zf = new ZipFile(f)) {
            return zf.getEntry("AndroidManifest.xml") != null && zf.getEntry("classes.dex") != null;
        } catch (Exception ignored) {
            return false;
        }
    }

    public static void clearCachedApk(Context ctx) {
        if (ctx == null) return;
        try {
            File dir = InstallPackageManager.getCacheDir(ctx);
            String[] names = new String[]{APK_CACHE_NAME, APK_CACHE_NAME + ".tmp", APK_META_NAME};
            for (String n : names) {
                File f = new File(dir, n);
                if (f.exists()) {
                    //noinspection ResultOfMethodCallIgnored
                    f.delete();
                }
            }
        } catch (Exception ignored) {
        }
    }

    public static void savePendingInstallPath(Context ctx, String path) {
        if (ctx == null || path == null || path.trim().isEmpty()) return;
        try {
            ctx.getApplicationContext()
                    .getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)
                    .edit()
                    .putString(KEY_PENDING_INSTALL_PATH, path.trim())
                    .putLong(KEY_PENDING_INSTALL_MS, System.currentTimeMillis())
                    .apply();
        } catch (Exception ignored) {
        }
    }

    public static File consumeRecentPendingInstallFile(Context ctx, long maxAgeMs) {
        if (ctx == null) return null;
        try {
            SharedPreferences sp = ctx.getApplicationContext().getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE);
            String path = sp.getString(KEY_PENDING_INSTALL_PATH, "");
            long ts = sp.getLong(KEY_PENDING_INSTALL_MS, 0L);
            sp.edit().remove(KEY_PENDING_INSTALL_PATH).remove(KEY_PENDING_INSTALL_MS).apply();
            if (path == null || path.trim().isEmpty()) return null;
            long age = System.currentTimeMillis() - ts;
            if (ts <= 0L || age < 0L || age > maxAgeMs) return null;
            File f = new File(path.trim());
            return (f.exists() && f.isFile()) ? f : null;
        } catch (Exception ignored) {
            return null;
        }
    }

    public static void clearPendingInstallPath(Context ctx) {
        if (ctx == null) return;
        try {
            ctx.getApplicationContext()
                    .getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)
                    .edit()
                    .remove(KEY_PENDING_INSTALL_PATH)
                    .remove(KEY_PENDING_INSTALL_MS)
                    .apply();
        } catch (Exception ignored) {
        }
    }

    public static String describeInstallFailureStatus(int status, String rawMessage) {
        switch (status) {
            case PackageInstaller.STATUS_FAILURE_CONFLICT:
                return "签名或包冲突：若旧版为早期测试签名包，请先卸载旧版后再安装";
            case PackageInstaller.STATUS_FAILURE_STORAGE:
                return "手机存储空间不足，请清理空间后重试";
            case PackageInstaller.STATUS_FAILURE_INVALID:
                return "安装包校验异常，已清理缓存，请重新点击更新";
            case PackageInstaller.STATUS_FAILURE_INCOMPATIBLE:
                return "当前系统版本不兼容此安装包";
            case PackageInstaller.STATUS_FAILURE_BLOCKED:
                return "系统拦截了安装，请检查「安装未知应用」或安全守护设置";
            default: {
                String m = rawMessage != null ? rawMessage.trim() : "";
                return m.isEmpty() ? "安装失败" : ("安装失败：" + m);
            }
        }
    }

    public static void installApkViaSession(Context ctx, File apkFile) throws IOException {
        if (ctx == null || apkFile == null || !apkFile.exists() || !apkFile.isFile()) {
            throw new IOException("安装包文件不存在");
        }
        Context appCtx = ctx.getApplicationContext();
        PackageInstaller installer = appCtx.getPackageManager().getPackageInstaller();
        PackageInstaller.SessionParams params =
                new PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL);
        long size = apkFile.length();
        params.setSize(size);
        params.setAppPackageName(appCtx.getPackageName());

        int sessionId = installer.createSession(params);
        PackageInstaller.Session session = null;
        boolean committed = false;
        try {
            session = installer.openSession(sessionId);
            try (InputStream is = new FileInputStream(apkFile);
                 OutputStream os = session.openWrite("base.apk", 0L, size)) {
                byte[] buf = new byte[16384];
                int n;
                while ((n = is.read(buf)) != -1) {
                    os.write(buf, 0, n);
                }
                session.fsync(os);
            }
            Intent cbIntent = new Intent(appCtx, ApkInstallResultReceiver.class);
            cbIntent.setAction(ApkInstallResultReceiver.ACTION_INSTALL_RESULT);
            int piFlags = PendingIntent.FLAG_UPDATE_CURRENT
                    | (Build.VERSION.SDK_INT >= 31 ? PendingIntent.FLAG_MUTABLE : 0);
            PendingIntent pi = PendingIntent.getBroadcast(appCtx, sessionId, cbIntent, piFlags);
            session.commit(pi.getIntentSender());
            committed = true;
        } finally {
            if (session != null) {
                if (!committed) {
                    try {
                        session.abandon();
                    } catch (Exception ignored) {
                    }
                }
                try {
                    session.close();
                } catch (Exception ignored) {
                }
            }
        }
    }

    public static boolean canRequestPackageInstalls(Context ctx) {
        if (ctx == null) return false;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            return ctx.getPackageManager().canRequestPackageInstalls();
        }
        return true;
    }

    public static Intent buildUnknownSourcesIntent(Context ctx) {
        Uri pkgUri = Uri.parse("package:" + ctx.getPackageName());
        return new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, pkgUri);
    }

    public static Intent buildInstallIntent(Context ctx, File apkFile) {
        Uri apkUri = InstallFileProvider.buildUri(ctx, apkFile);
        Intent intent = new Intent(Intent.ACTION_VIEW);
        intent.setDataAndType(apkUri, "application/vnd.android.package-archive");
        intent.setClipData(ClipData.newRawUri("apk", apkUri));
        intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK);
        return intent;
    }
}
